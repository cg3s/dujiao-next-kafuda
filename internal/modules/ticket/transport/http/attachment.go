package tickethttp

import (
	"encoding/json"
	"io"
	"net/http"

	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/gin-gonic/gin"
)

const (
	maxPayloadBytes = 64 << 10
	maxUploadBytes  = app.MaxAttachments*app.MaxAttachmentBytes + maxPayloadBytes + (64 << 10)
)

// Bound simultaneous allocations for large decoded images. Text-only requests
// and all existing checkout/order operations bypass this limit.
var imageSlots = make(chan struct{}, 2)

func (h *Handler) upload(c *gin.Context, a app.Actor, ref app.Ref, op string) {
	select {
	case imageSlots <- struct{}{}:
		defer func() { <-imageSlots }()
	default:
		respond(c, nil, app.ErrLimited)
		return
	}
	result, err := h.s.ExecuteWithImages(a, ref, op, func() (app.Command, [][]byte, error) {
		return readImages(c)
	})
	respond(c, result, err)
}

// Stream parts to bounded in-memory buffers. ParseMultipartForm would spill
// unsanitized private uploads to the OS temporary directory.
func readImages(c *gin.Context) (app.Command, [][]byte, error) {
	var cmd app.Command
	if c.Request.ContentLength > maxUploadBytes {
		return cmd, nil, app.ErrAttachmentInvalid
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes)
	reader, err := c.Request.MultipartReader()
	if err != nil {
		return cmd, nil, app.ErrAttachmentInvalid
	}
	var payload bool
	var images [][]byte
	for {
		part, e := reader.NextRawPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			return cmd, nil, app.ErrAttachmentInvalid
		}
		switch part.FormName() {
		case "payload":
			if payload || part.FileName() != "" {
				return cmd, nil, app.ErrInvalid
			}
			data, err := io.ReadAll(io.LimitReader(part, maxPayloadBytes+1))
			if err != nil || len(data) > maxPayloadBytes || json.Unmarshal(data, &cmd) != nil {
				return cmd, nil, app.ErrInvalid
			}
			payload = true
		case "images":
			if len(images) >= app.MaxAttachments {
				return cmd, nil, app.ErrAttachmentInvalid
			}
			data, err := io.ReadAll(io.LimitReader(part, app.MaxAttachmentBytes+1))
			if err != nil || len(data) == 0 || len(data) > app.MaxAttachmentBytes {
				return cmd, nil, app.ErrAttachmentInvalid
			}
			images = append(images, data)
		default:
			return cmd, nil, app.ErrAttachmentInvalid
		}
	}
	if !payload {
		return cmd, nil, app.ErrInvalid
	}
	return cmd, images, nil
}

func (h *Handler) Attachment(kind string) gin.HandlerFunc { return h.handle(kind, "attachment") }

func (h *Handler) download(c *gin.Context, a app.Actor, ref app.Ref) {
	id, err := ginutil.ParseParamUint(c, "attachment_id")
	if err != nil {
		respond(c, nil, app.ErrMissing)
		return
	}
	image, err := h.s.Attachment(a, ref, id)
	if err != nil {
		respond(c, nil, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", "inline")
	c.Data(http.StatusOK, image.MIME, image.Data)
}
