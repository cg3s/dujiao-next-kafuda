package integrationtest

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	tickethttp "github.com/dujiao-next/internal/modules/ticket/transport/http"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func samples(t *testing.T) ([]byte, []byte) {
	t.Helper()
	pic := image.NewRGBA(image.Rect(0, 0, 4, 5))
	var p, j bytes.Buffer
	require.NoError(t, png.Encode(&p, pic))
	require.NoError(t, jpeg.Encode(&j, pic, nil))
	// Include an APP1 metadata marker and data after PNG's end marker. Neither
	// should be observable in the stored image or its download response.
	meta := []byte("Exif\x00\x00private-test-marker")
	jpg := append([]byte{255, 216, 255, 225, 0, byte(len(meta) + 2)}, meta...)
	return append(p.Bytes(), meta...), append(jpg, j.Bytes()[2:]...)
}

func TestAttachmentHTTP(t *testing.T) {
	db, m, _ := setup(t)
	cfg := enable(t, m.Service)
	router := gin.New()
	group := router.Group("/guest")
	tickethttp.RegisterGuestRoutes(group, group, m.Handler)
	admin := router.Group("/admin", func(c *gin.Context) { c.Set("admin_id", uint(1)) })
	tickethttp.RegisterAdminRoutes(admin, m.Handler)
	user := router.Group("/user", func(c *gin.Context) { c.Set("user_id", uint(9)) })
	tickethttp.RegisterUserRoutes(user, user, m.Handler)
	guestAuth := "Guest " + base64.RawURLEncoding.EncodeToString([]byte("test@example.test\nguest-test"))
	post := func(path string, cmd app.Command, images ...[]byte) response {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		payload, err := json.Marshal(cmd)
		require.NoError(t, err)
		require.NoError(t, form.WriteField("payload", string(payload)))
		for _, img := range images {
			part, err := form.CreateFormFile("images", "private-test-marker.png")
			require.NoError(t, err)
			_, err = part.Write(img)
			require.NoError(t, err)
		}
		require.NoError(t, form.Close())
		req := httptest.NewRequest(http.MethodPost, path, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		if strings.HasPrefix(path, "/guest/") {
			req.Header.Set("Authorization", guestAuth)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var out response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out
	}
	get := func(path string, auth string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		return rec
	}
	denied := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		var out response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		require.Equal(t, 404, out.Code)
	}

	const guestPath = "/guest/orders/GUEST-1/tickets"
	p, j := samples(t)
	cmd := createCommand()
	require.Equal(t, 403, post(guestPath, cmd, p).Code)
	cfg.AttachmentsEnabled = true
	require.NoError(t, m.Service.SaveConfig(cfg))
	require.Equal(t, 400, post(guestPath, cmd, p, p, p, p).Code)
	require.Equal(t, 400, post(guestPath, cmd, p, []byte("<svg />")).Code)
	require.Equal(t, 400, post(guestPath, cmd, make([]byte, app.MaxAttachmentBytes+1)).Code)
	created := post(guestPath, cmd, p, j)
	require.Zero(t, created.Code)
	require.Equal(t, created, post(guestPath, cmd, p, j))
	require.Equal(t, 409, post(guestPath, cmd, j, p).Code)
	no := created.Data.TicketNo
	ref := app.Ref{No: no}
	detail, err := m.Service.Detail(t.Context(), guest("GUEST-1"), ref)
	require.NoError(t, err)
	require.Len(t, detail.Messages, 1)
	images := detail.Messages[0].Attachments
	require.Len(t, images, 2)
	conversation := guestPath + "/" + no
	for i, mime := range []string{"image/png", "image/jpeg"} {
		img := images[i]
		require.Equal(t, mime, img.MIME)
		require.Equal(t, 4, img.Width)
		require.Equal(t, 5, img.Height)
		require.Positive(t, img.ID)
		require.Less(t, uint64(img.ID), uint64(1)<<53)
		suffix := fmt.Sprintf("/attachments/%d", img.ID)
		rec := get(conversation+suffix, guestAuth)
		require.Equal(t, mime, rec.Header().Get("Content-Type"))
		require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		require.Equal(t, img.Size, rec.Body.Len())
		require.NotContains(t, rec.Body.String(), "private-test-marker")
		_, _, err := image.Decode(rec.Body)
		require.NoError(t, err)
		denied(get(conversation+suffix, ""))
		denied(get("/guest/orders/GUEST-2/tickets/"+no+suffix, guestAuth))
		denied(get("/user/tickets/"+no+suffix, ""))
		require.Equal(t, mime, get("/admin/tickets/1"+suffix, "").Header().Get("Content-Type"))
	}
	private := post("/admin/tickets/1/notes", app.Command{RequestID: "private-note", Version: 1, Body: "staff only"}, j)
	require.Zero(t, private.Code)
	agent, err := m.Service.Detail(t.Context(), app.Actor{AdminID: 1}, app.Ref{ID: 1})
	require.NoError(t, err)
	require.Len(t, agent.Notes, 1)
	require.Len(t, agent.Notes[0].Attachments, 1)
	privateID := strconv.FormatUint(uint64(agent.Notes[0].Attachments[0].ID), 10)
	denied(get(conversation+"/attachments/"+privateID, guestAuth))
	require.Equal(t, "image/jpeg", get("/admin/tickets/1/attachments/"+privateID, "").Header().Get("Content-Type"))
	require.NotContains(t, get(conversation, guestAuth).Body.String(), privateID)
	require.NotContains(t, get(conversation+"/messages", guestAuth).Body.String(), privateID)

	reply := app.Command{RequestID: "reply-example", Version: 2, Body: "We checked the order", Action: "processing"}
	require.Zero(t, post("/admin/tickets/1/messages", reply, p).Code)
	require.Zero(t, post(conversation+"/messages", app.Command{RequestID: "customer-reply", Version: 2, Body: "Thanks"}, j).Code)
	history, err := m.Service.Messages(guest("GUEST-1"), ref, 3)
	require.NoError(t, err)
	require.Len(t, history.Messages, 2)
	require.Len(t, history.Messages[1].Attachments, 1)
	member := post("/user/orders/MEMBER-1/tickets", cmd, j)
	require.Zero(t, member.Code)
	memberPath := "/user/tickets/" + member.Data.TicketNo
	memberDetail, err := m.Service.Detail(t.Context(), app.Actor{UserID: 9}, app.Ref{No: member.Data.TicketNo})
	require.NoError(t, err)
	memberImg := fmt.Sprintf("/attachments/%d", memberDetail.Messages[0].Attachments[0].ID)
	require.Equal(t, "image/jpeg", get(memberPath+memberImg, "").Header().Get("Content-Type"))
	denied(get(conversation+memberImg, guestAuth))
	denied(get("/admin/tickets/1"+memberImg, ""))

	cfg.AttachmentsEnabled = false
	require.NoError(t, m.Service.SaveConfig(cfg))
	require.Equal(t, 403, post(conversation+"/messages", app.Command{RequestID: "next-message", Version: 3, Body: "more"}, j).Code)
	guestImage := fmt.Sprintf("%s/attachments/%d", conversation, images[0].ID)
	require.Equal(t, "image/png", get(guestImage, guestAuth).Header().Get("Content-Type"))
	_, err = m.Service.Execute(guest("GUEST-1"), ref, "close", app.Command{RequestID: "close-test", Version: 3})
	require.NoError(t, err)
	cutoff := time.Now().UTC().AddDate(0, 0, -cfg.AttachmentRetentionDays-1)
	require.NoError(t, db.Model(&d.Ticket{}).Where("id = ?", 1).Update("closed_at", cutoff).Error)
	denied(get(guestImage, guestAuth))
	denied(get("/admin/tickets/1/attachments/"+privateID, ""))
	require.NotContains(t, get(conversation, guestAuth).Body.String(), "attachments\"")
	require.NoError(t, m.Service.CleanupAttachments(cfg.AttachmentRetentionDays))
	var n int64
	require.NoError(t, db.Model(&d.Attachment{}).Count(&n).Error)
	require.Equal(t, int64(1), n)
	require.Equal(t, "image/jpeg", get(memberPath+memberImg, "").Header().Get("Content-Type"))
}

func TestRejectImagesBeforePersistence(t *testing.T) {
	db, m, _ := setup(t)
	cfg := enable(t, m.Service)
	cfg.AttachmentsEnabled = true
	require.NoError(t, m.Service.SaveConfig(cfg))
	ctx := t.Context()
	p, _ := samples(t)
	cmd := createCommand()
	_, err := m.Service.ExecuteWithImages(guest("GUEST-1"), app.Ref{No: "unknown"}, "messages", func() (app.Command, [][]byte, error) {
		t.Fatal("read before checking ticket scope")
		return cmd, nil, nil
	})
	require.ErrorIs(t, err, app.ErrMissing)
	for _, dims := range [][2]uint32{{8193, 1}, {4000, 4000}} {
		oversized := bytes.Clone(p)
		binary.BigEndian.PutUint32(oversized[16:20], dims[0])
		binary.BigEndian.PutUint32(oversized[20:24], dims[1])
		binary.BigEndian.PutUint32(oversized[29:33], crc32.ChecksumIEEE(oversized[12:29]))
		_, err = m.Service.ExecuteWithImages(guest("GUEST-1"), app.Ref{}, "create", func() (app.Command, [][]byte, error) {
			return cmd, [][]byte{oversized}, nil
		})
		require.ErrorIs(t, err, app.ErrAttachmentInvalid)
	}
	// A failed insert must roll back the public message, ticket and active slot.
	require.NoError(t, db.Exec("CREATE TRIGGER fail_attachment BEFORE INSERT ON support_ticket_attachments BEGIN SELECT RAISE(ABORT,'storage full'); END").Error)
	_, err = m.Service.ExecuteWithImages(guest("GUEST-1"), app.Ref{}, "create", func() (app.Command, [][]byte, error) {
		return cmd, [][]byte{p}, nil
	})
	require.Error(t, err)
	list, err := m.Service.List(guest("GUEST-1"), contract.Filter{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Zero(t, list.Total)
	created, err := m.Service.Execute(guest("GUEST-1"), app.Ref{}, "create", cmd)
	require.NoError(t, err)
	require.False(t, created.Duplicate)
	detail, err := m.Service.Detail(ctx, guest("GUEST-1"), app.Ref{No: created.TicketNo})
	require.NoError(t, err)
	require.Len(t, detail.Messages, 1)
	require.Empty(t, detail.Messages[0].Attachments)
}
