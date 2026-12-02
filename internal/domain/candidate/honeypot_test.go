package candidate

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestHoneypotReturnsSameSuccessWithoutServiceOrPDFProcessing(t *testing.T) {
	app := fiber.New()
	// Serviço nil: qualquer tentativa de persistir/processar seria uma falha.
	NewHandler(nil).RegisterPublicRoutes(app.Group("/api/v1"))
	url := "/api/v1/public/campaigns/00000000-0000-4000-8000-000000000001/applications"
	req := httptest.NewRequest("POST", url, bytes.NewBufferString(`{"website":"synthetic-bot"}`))
	req.Header.Set("Content-Type", "application/json")
	jsonResp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = jsonResp.Body.Close() }()
	jsonBody, err := io.ReadAll(jsonResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("website", "synthetic-bot"); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("POST", url+"/resume-file", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	pdfResp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pdfResp.Body.Close() }()
	pdfBody, err := io.ReadAll(pdfResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if jsonResp.StatusCode != 200 || pdfResp.StatusCode != 200 || !bytes.Equal(jsonBody, pdfBody) {
		t.Fatal("honeypot inconsistente entre JSON e multipart")
	}
}
