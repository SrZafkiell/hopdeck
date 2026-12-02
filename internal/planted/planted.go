// Package planted holds findings planted for a negative test of the code scanning. It
// is never merged.
package planted

import (
	"net/http"
	"os/exec"

	jwt "github.com/dgrijalva/jwt-go"
)

// Run starts the command that a request names: a planted command injection, for CodeQL
// and gosec to find.
func Run(w http.ResponseWriter, r *http.Request) {
	out, _ := exec.Command("sh", "-c", r.URL.Query().Get("cmd")).Output()
	_, _ = w.Write(out)
}

// Audience calls a function with a known vulnerability, for govulncheck to find.
func Audience(claims jwt.MapClaims) bool {
	return claims.VerifyAudience("planted", true)
}
