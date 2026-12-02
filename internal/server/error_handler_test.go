package server

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestRecoveredPanicIsOpaqueJSONAndDoesNotExposeDetails(t *testing.T) {
	app := New(testConfig())
	app.Get("/panic", func(c *fiber.Ctx) error { panic("synthetic confidential database detail") })
	resp, err := app.Test(httptest.NewRequest("GET", "/panic", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 500 || string(body) != `{"success":false,"error":"erro interno"}` {
		t.Fatalf("resposta de panic inesperada: status=%d", resp.StatusCode)
	}
	if strings.Contains(string(body), "confidential") {
		t.Fatal("erro vazou detalhe interno")
	}
}
