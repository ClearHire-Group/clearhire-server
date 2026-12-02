package server

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestAccessLogDoesNotExposeCredentialsInURLOrHeaders(t *testing.T) {
	var output bytes.Buffer
	app := fiber.New()
	app.Use(requestLogger(&output))
	app.Post("/api/v1/auth/password-reset/:token", func(c *fiber.Ctx) error { return c.SendStatus(200) })
	secret := "synthetic-single-use-secret"
	req := httptest.NewRequest("POST", "/api/v1/auth/password-reset/"+secret+"?token="+secret, nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Cookie", "refreshToken="+secret)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	logged := output.String()
	if strings.Contains(logged, secret) || strings.Contains(logged, "password-reset") {
		t.Fatalf("access log contém URL ou credencial")
	}
	if !strings.Contains(logged, "POST") || !strings.Contains(logged, "200") {
		t.Fatal("access log perdeu método/status")
	}
}
