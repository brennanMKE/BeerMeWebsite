package operations_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
)

func pngBytes(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 40))
	for x := range 64 {
		img.Set(x, x%40, color.RGBA{200, 120, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// upload posts a multipart form; fields with a nil file are plain values.
func (h *harness) upload(url, authz string, file []byte, alt string) resp {
	h.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if alt != "" {
		mw.WriteField("alt", alt)
	}
	if file != nil {
		fw, _ := mw.CreateFormFile("file", "banner.png")
		fw.Write(file)
	}
	mw.Close()
	req, _ := http.NewRequest("POST", url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if id, ok := strings.CutPrefix(authz, "session:"); ok {
		req.Header.Set("X-Test-Session", id)
	} else if authz != "" {
		req.Header.Set("Authorization", "Bearer "+authz)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{Code: res.StatusCode, Body: b, Hdr: res.Header}
}

func TestMultipartUpload(t *testing.T) {
	h := setup(t)
	url := h.srv.URL + "/api/v1/admin/locations/sf/images"
	key := h.key(h.orgID, apikeys.NewKey{Scopes: []string{apikeys.ImagesWrite}})

	r := h.upload(url, key, pngBytes(t), "An orange line on white")
	if r.Code != 201 {
		t.Fatalf("upload = %d %s", r.Code, r.Body)
	}
	var img admin.ImageView
	r.json(t, &img)
	if img.Width != 64 || img.Alt != "An orange line on white" || img.Filename != "banner.png" || !strings.HasPrefix(img.Thumb, "/media/") {
		t.Errorf("uploaded %+v", img)
	}
	cases := map[string]struct {
		file []byte
		alt  string
		code int
	}{
		"no alt":    {pngBytes(t), "", 400},
		"not image": {[]byte("%PDF-1.7 hello"), "A document", 400},
		"no file":   {nil, "Nothing", 400},
		"too big":   {bytes.Repeat([]byte{0}, 15<<20+10), "Huge", 413},
	}
	for name, c := range cases {
		if r := h.upload(url, key, c.file, c.alt); r.Code != c.code || r.problem(t).Error.Message == "" {
			t.Errorf("%s = %d %s", name, r.Code, r.Body)
		}
	}
	// JSON is refused with a hint; a read-only key is refused.
	if r := h.do("POST", "/api/v1/admin/locations/sf/images", key, map[string]any{"alt": "x"}); r.Code != 415 || !strings.Contains(r.problem(t).Error.Message, "multipart") {
		t.Errorf("json upload = %d %s", r.Code, r.Body)
	}
	ro := h.key(h.orgID, apikeys.NewKey{Preset: apikeys.PresetReadOnly})
	if r := h.upload(url, ro, pngBytes(t), "x"); r.Code != 403 {
		t.Errorf("read-only upload = %d", r.Code)
	}

	// Over MCP: a ticket, then the curl it describes, once.
	text, isErr := h.call("/admin/mcp", key, "create_image_upload", map[string]any{"slug": "sf", "alt": "A ticketed picture"})
	if isErr {
		t.Fatalf("create_image_upload = %s", text)
	}
	var ticket struct{ UploadURL, Curl string }
	json.Unmarshal([]byte(text), &ticket)
	secret := regexp.MustCompile(`bmu_[A-Za-z0-9_-]{43}`).FindString(ticket.Curl)
	if secret == "" || strings.Contains(ticket.UploadURL, secret) || !strings.Contains(ticket.Curl, "-F file=@IMAGE") {
		t.Fatalf("ticket %+v", ticket)
	}
	if r := h.upload(ticket.UploadURL, "bmu_"+strings.Repeat("A", 43), pngBytes(t), ""); r.Code != 401 {
		t.Errorf("wrong ticket secret = %d", r.Code)
	}
	if r := h.upload(ticket.UploadURL, secret, []byte("not an image"), ""); r.Code != 400 {
		t.Errorf("ticket with a bad file = %d %s", r.Code, r.Body)
	}
	r = h.upload(ticket.UploadURL, secret, pngBytes(t), "")
	if r.Code != 201 || !strings.Contains(string(r.Body), "A ticketed picture") {
		t.Fatalf("ticket upload = %d %s", r.Code, r.Body)
	}
	if r := h.upload(ticket.UploadURL, secret, pngBytes(t), ""); r.Code != 401 {
		t.Errorf("ticket reused = %d", r.Code)
	}
	var via string
	h.pool.QueryRow(t.Context(), `SELECT via FROM audit_log WHERE action = 'image.uploaded' ORDER BY id DESC LIMIT 1`).Scan(&via)
	if via != "upload" {
		t.Errorf("ticket audit via %q", via)
	}
}
