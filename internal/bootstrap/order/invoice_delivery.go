package orderwiring

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	notificationsmtp "github.com/dujiao-next/internal/modules/notification/infrastructure/smtp"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordertransport "github.com/dujiao-next/internal/modules/order/transport/http"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/dujiao-next/internal/telegramidentity"
)

const defaultInvoiceStorageRoot = "./data/invoices"

// InvoiceEmailSender abstracts sending an invoice email with binary attachment for testing.
type InvoiceEmailSender func(toEmail string, input notificationcontract.InvoiceEmailInput, locale string) error

// InvoiceDeliveryOptions configures the private invoice file store and email dispatcher.
type InvoiceDeliveryOptions struct {
	StorageRoot        string
	OrderStore         ordercontract.Store
	UserStore          usercontract.Store
	SettingService     *settingsapp.Service
	EmailBrandResolver mailbrand.Resolver
	BaseEmailConfig    config.EmailConfig
	CustomEmailSender  InvoiceEmailSender
}

// InvoiceDeliveryManager manages private invoice file persistence and SMTP attachment delivery.
type InvoiceDeliveryManager struct {
	storageRoot        string
	orderStore         ordercontract.Store
	userStore          usercontract.Store
	settingService     *settingsapp.Service
	emailBrandResolver mailbrand.Resolver
	baseEmailConfig    config.EmailConfig
	customEmailSender  InvoiceEmailSender
}

// NewInvoiceDeliveryManager builds an InvoiceDeliveryManager with safe defaults.
func NewInvoiceDeliveryManager(opts InvoiceDeliveryOptions) *InvoiceDeliveryManager {
	root := strings.TrimSpace(opts.StorageRoot)
	if root == "" {
		root = defaultInvoiceStorageRoot
	}
	return &InvoiceDeliveryManager{
		storageRoot:        root,
		orderStore:         opts.OrderStore,
		userStore:          opts.UserStore,
		settingService:     opts.SettingService,
		emailBrandResolver: opts.EmailBrandResolver,
		baseEmailConfig:    opts.BaseEmailConfig,
		customEmailSender:  opts.CustomEmailSender,
	}
}

func newInvoiceDeliveryManagerFromContainer(c *container.Container) *InvoiceDeliveryManager {
	if c == nil || c.OrderStore == nil {
		return nil
	}
	var baseEmailCfg config.EmailConfig
	if c.Config != nil {
		baseEmailCfg = c.Config.Email
	}
	return NewInvoiceDeliveryManager(InvoiceDeliveryOptions{
		StorageRoot:        defaultInvoiceStorageRoot,
		OrderStore:         c.OrderStore,
		UserStore:          c.UserStore,
		SettingService:     c.SettingService,
		EmailBrandResolver: c.EmailBrandResolver,
		BaseEmailConfig:    baseEmailCfg,
	})
}

// UploadInvoiceFile validates and saves the invoice file privately, updates order metadata,
// optionally marks the invoice as issued, and sends the invoice email outside DB transactions.
func (m *InvoiceDeliveryManager) UploadInvoiceFile(ctx context.Context, input ordertransport.InvoiceUploadInput) (*ordertransport.InvoiceUploadResult, error) {
	if m == nil || m.orderStore == nil || input.OrderID == 0 {
		return nil, ordertransport.ErrOrderNotFound
	}
	if len(input.Data) == 0 {
		return nil, ordertransport.ErrInvoiceFileInvalid
	}
	if len(input.Data) > ordertransport.MaxInvoiceFileBytes {
		return nil, ordertransport.ErrInvoiceFileTooLarge
	}

	ext, mimeType, err := validateInvoiceFile(input.FileName, input.Data)
	if err != nil {
		return nil, err
	}

	order, err := m.orderStore.GetByID(input.OrderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, ordertransport.ErrOrderNotFound
	}
	if !order.InvoiceRequested {
		return nil, ordertransport.ErrOrderInvoiceStatusInvalid
	}

	now := time.Now().UTC()
	displayName := sanitizeInvoiceDisplayName(input.FileName, order.OrderNo, ext)
	storageKey, err := generateInvoiceStorageKey(order.ID, ext, now)
	if err != nil {
		return nil, err
	}
	targetPath, err := resolveInvoiceFilePath(m.storageRoot, storageKey)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(targetPath, input.Data, 0o600); err != nil {
		return nil, err
	}

	oldStorageKey := invoiceInfoString(order.InvoiceInfoJSON, "file_storage_key")
	nextInfo := cloneJSONMap(order.InvoiceInfoJSON)
	nextInfo["file_name"] = displayName
	nextInfo["file_storage_key"] = storageKey
	nextInfo["file_mime"] = mimeType
	nextInfo["file_size"] = int64(len(input.Data))
	nextInfo["file_uploaded_at"] = now.Format(time.RFC3339)
	delete(nextInfo, "email_sent_at")
	delete(nextInfo, "email_sent_to")

	updates := map[string]interface{}{
		"invoice_info_json": nextInfo,
		"updated_at":        now,
	}
	if input.AutoMarkIssued {
		updates["invoice_status"] = constants.OrderInvoiceStatusIssued
	}
	if err := m.orderStore.UpdateFields(order.ID, updates); err != nil {
		_ = os.Remove(targetPath)
		return nil, err
	}

	if oldStorageKey != "" && oldStorageKey != storageKey {
		if oldPath, pathErr := resolveInvoiceFilePath(m.storageRoot, oldStorageKey); pathErr == nil {
			_ = os.Remove(oldPath)
		}
	}

	updatedOrder, err := m.orderStore.GetByID(order.ID)
	if err != nil || updatedOrder == nil {
		updatedOrder = order
		updatedOrder.InvoiceInfoJSON = nextInfo
		if input.AutoMarkIssued {
			updatedOrder.InvoiceStatus = constants.OrderInvoiceStatusIssued
		}
		updatedOrder.UpdatedAt = now
	}

	result := &ordertransport.InvoiceUploadResult{
		Order:     updatedOrder,
		EmailSent: false,
	}
	if !input.SendEmail {
		return result, nil
	}

	recipient, sendErr := m.sendInvoiceEmailForOrder(ctx, updatedOrder, displayName, mimeType, input.Data)
	if sendErr != nil {
		logger.Warnw("order_invoice_email_send_failed",
			"order_id", updatedOrder.ID,
			"order_no", updatedOrder.OrderNo,
			"error", sendErr,
		)
		result.EmailError = safeInvoiceEmailError(sendErr)
		return result, nil
	}

	sentOrder := m.recordInvoiceEmailSent(updatedOrder, recipient)
	result.Order = sentOrder
	result.EmailSent = true
	return result, nil
}

// ResendInvoiceEmail loads the stored invoice file and resends it to the order's invoice recipient email.
func (m *InvoiceDeliveryManager) ResendInvoiceEmail(ctx context.Context, orderID uint) (*ordertransport.InvoiceUploadResult, error) {
	if m == nil || m.orderStore == nil || orderID == 0 {
		return nil, ordertransport.ErrOrderNotFound
	}
	order, err := m.orderStore.GetByID(orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, ordertransport.ErrOrderNotFound
	}
	if !order.InvoiceRequested {
		return nil, ordertransport.ErrOrderInvoiceStatusInvalid
	}

	file, err := m.ReadInvoiceFileByOrder(order)
	if err != nil {
		return nil, err
	}

	recipient, sendErr := m.sendInvoiceEmailForOrder(ctx, order, file.FileName, file.MimeType, file.Data)
	if sendErr != nil {
		logger.Warnw("order_invoice_email_resend_failed",
			"order_id", order.ID,
			"order_no", order.OrderNo,
			"error", sendErr,
		)
		return nil, fmt.Errorf("%w: %s", ordertransport.ErrInvoiceEmailFailed, safeInvoiceEmailError(sendErr))
	}

	updatedOrder := m.recordInvoiceEmailSent(order, recipient)
	return &ordertransport.InvoiceUploadResult{
		Order:     updatedOrder,
		EmailSent: true,
	}, nil
}

// ReadInvoiceFileByOrder reads the privately stored invoice file for an order.
func (m *InvoiceDeliveryManager) ReadInvoiceFileByOrder(order *orderdomain.Order) (*ordertransport.InvoiceFileDownload, error) {
	if m == nil || order == nil || !order.InvoiceRequested {
		return nil, ordertransport.ErrInvoiceFileNotFound
	}
	storageKey := invoiceInfoString(order.InvoiceInfoJSON, "file_storage_key")
	if storageKey == "" {
		return nil, ordertransport.ErrInvoiceFileNotFound
	}
	targetPath, err := resolveInvoiceFilePath(m.storageRoot, storageKey)
	if err != nil {
		return nil, ordertransport.ErrInvoiceFileNotFound
	}
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ordertransport.ErrInvoiceFileNotFound
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, ordertransport.ErrInvoiceFileNotFound
	}
	fileName := invoiceInfoString(order.InvoiceInfoJSON, "file_name")
	if fileName == "" {
		fileName = "invoice-" + strings.TrimSpace(order.OrderNo) + filepath.Ext(storageKey)
	}
	mimeType := invoiceInfoString(order.InvoiceInfoJSON, "file_mime")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return &ordertransport.InvoiceFileDownload{
		FileName: fileName,
		MimeType: mimeType,
		Data:     data,
	}, nil
}

func (m *InvoiceDeliveryManager) recordInvoiceEmailSent(order *orderdomain.Order, recipient string) *orderdomain.Order {
	if order == nil || m.orderStore == nil {
		return order
	}
	now := time.Now().UTC()
	nextInfo := cloneJSONMap(order.InvoiceInfoJSON)
	nextInfo["email_sent_at"] = now.Format(time.RFC3339)
	nextInfo["email_sent_to"] = recipient
	if err := m.orderStore.UpdateFields(order.ID, map[string]interface{}{
		"invoice_info_json": nextInfo,
		"updated_at":        now,
	}); err != nil {
		logger.Warnw("order_invoice_email_sent_meta_update_failed",
			"order_id", order.ID,
			"error", err,
		)
		return order
	}
	if refreshed, err := m.orderStore.GetByID(order.ID); err == nil && refreshed != nil {
		return refreshed
	}
	order.InvoiceInfoJSON = nextInfo
	order.UpdatedAt = now
	return order
}

func (m *InvoiceDeliveryManager) sendInvoiceEmailForOrder(ctx context.Context, order *orderdomain.Order, fileName, mimeType string, fileData []byte) (string, error) {
	recipient := invoiceInfoString(order.InvoiceInfoJSON, "email")
	if recipient == "" || telegramidentity.IsPlaceholderEmail(recipient) {
		return "", notificationcontract.ErrInvalidEmail
	}
	if _, err := mail.ParseAddress(recipient); err != nil {
		return "", notificationcontract.ErrInvalidEmail
	}

	locale := m.resolveOrderLocale(order)
	brand, err := m.resolveOrderEmailBrand(ctx, order)
	if err != nil {
		logger.Warnw("order_invoice_email_brand_resolve_failed",
			"order_id", order.ID,
			"error", err,
		)
	}

	emailInput := notificationcontract.InvoiceEmailInput{
		OrderNo:            order.OrderNo,
		InvoiceTitle:       invoiceInfoString(order.InvoiceInfoJSON, "title"),
		Amount:             order.TotalAmount,
		Currency:           order.Currency,
		SiteName:           brand.SiteName,
		SiteURL:            brand.SiteURL,
		AttachmentName:     fileName,
		AttachmentMimeType: mimeType,
		AttachmentData:     fileData,
		MailBrand:          brand,
	}

	if m.customEmailSender != nil {
		if err := m.customEmailSender(recipient, emailInput, locale); err != nil {
			return "", err
		}
		return recipient, nil
	}

	smtpCfg := m.baseEmailConfig
	if m.settingService != nil {
		setting, settingErr := m.settingService.GetSMTPSetting(m.baseEmailConfig)
		if settingErr != nil {
			return "", settingErr
		}
		smtpCfg = settingsmessaging.SMTPSettingToConfig(setting)
	}
	sender := notificationsmtp.New(&smtpCfg)
	if err := sender.SendInvoiceEmail(recipient, emailInput, locale); err != nil {
		return "", err
	}
	return recipient, nil
}

func (m *InvoiceDeliveryManager) resolveOrderLocale(order *orderdomain.Order) string {
	if order == nil {
		return ""
	}
	if order.UserID != 0 && m.userStore != nil {
		if user, err := m.userStore.GetByID(order.UserID); err == nil && user != nil {
			if locale := strings.TrimSpace(user.Locale); locale != "" {
				return locale
			}
		}
	}
	return strings.TrimSpace(order.GuestLocale)
}

func (m *InvoiceDeliveryManager) resolveOrderEmailBrand(ctx context.Context, order *orderdomain.Order) (mailbrand.Brand, error) {
	if order == nil {
		return mailbrand.Brand{}, nil
	}
	scope := mailbrand.Scope{}
	if order.ResellerID != nil {
		scope.ResellerID = order.ResellerID
		scope.Host = order.ResellerDomain
	}
	if m.emailBrandResolver != nil {
		return m.emailBrandResolver.ResolveEmailBrand(ctx, scope)
	}
	if order.ResellerID != nil {
		return mailbrand.ResellerFallback(order.ResellerDomain), nil
	}
	if m.settingService != nil {
		brand, err := m.settingService.GetSiteBrand()
		if err != nil {
			return mailbrand.Brand{}, err
		}
		return mailbrand.Brand{
			SiteName: strings.TrimSpace(brand.SiteName),
			SiteURL:  strings.TrimRight(strings.TrimSpace(brand.SiteURL), "/"),
		}, nil
	}
	return mailbrand.Brand{}, nil
}

func validateInvoiceFile(rawName string, data []byte) (string, string, error) {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(rawName)))
	switch ext {
	case ".pdf":
		if len(data) < 5 || !bytes.HasPrefix(data, []byte("%PDF-")) {
			return "", "", ordertransport.ErrInvoiceFileInvalid
		}
		return ".pdf", "application/pdf", nil
	case ".ofd":
		// OFD is an Open Fixed-layout Document packaged as a ZIP container.
		if len(data) < 4 || !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			return "", "", ordertransport.ErrInvoiceFileInvalid
		}
		return ".ofd", "application/ofd", nil
	case ".png":
		if len(data) < 8 || !bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
			return "", "", ordertransport.ErrInvoiceFileInvalid
		}
		return ".png", "image/png", nil
	case ".jpg", ".jpeg":
		if len(data) < 3 || !bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}) {
			return "", "", ordertransport.ErrInvoiceFileInvalid
		}
		if ext == ".jpeg" {
			return ".jpeg", "image/jpeg", nil
		}
		return ".jpg", "image/jpeg", nil
	default:
		return "", "", ordertransport.ErrInvoiceFileInvalid
	}
}

func sanitizeInvoiceDisplayName(rawName, orderNo, ext string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(rawName), "\\", "/"))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	var b strings.Builder
	for _, r := range stem {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == '"' || r == ':' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|' {
			continue
		}
		b.WriteRune(r)
	}
	cleanedStem := strings.Trim(strings.TrimSpace(b.String()), ".")
	if cleanedStem == "" {
		cleanedStem = "invoice-" + strings.TrimSpace(orderNo)
	}
	runes := []rune(cleanedStem)
	if len(runes) > 100 {
		cleanedStem = string(runes[:100])
	}
	return cleanedStem + ext
}

func generateInvoiceStorageKey(orderID uint, ext string, now time.Time) (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d/%02d/order-%d-%s%s",
		now.UTC().Year(),
		now.UTC().Month(),
		orderID,
		hex.EncodeToString(raw[:]),
		ext,
	), nil
}

func resolveInvoiceFilePath(root, storageKey string) (string, error) {
	key := strings.TrimSpace(storageKey)
	if key == "" || strings.Contains(key, "\\") || strings.HasPrefix(key, "/") || strings.Contains(key, "..") {
		return "", ordertransport.ErrInvoiceFileNotFound
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absRoot, filepath.FromSlash(key))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ordertransport.ErrInvoiceFileNotFound
	}
	return absTarget, nil
}

func cloneJSONMap(src jsonmap.JSON) jsonmap.JSON {
	dst := make(jsonmap.JSON, len(src)+6)
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func invoiceInfoString(info jsonmap.JSON, key string) string {
	if len(info) == 0 {
		return ""
	}
	v, ok := info[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func safeInvoiceEmailError(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, notificationcontract.ErrEmailServiceDisabled):
		return "SMTP email service is disabled"
	case errors.Is(err, notificationcontract.ErrEmailNotConfigured):
		return "SMTP email service is not configured"
	case errors.Is(err, notificationcontract.ErrInvalidEmail):
		return "Invalid invoice recipient email"
	default:
		return "SMTP delivery failed"
	}
}
