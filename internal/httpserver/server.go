package httpserver

import (
	"embed"
	"html/template"
	"log"
	"net/http"

	"github.com/example/twitch-top-clips/internal/twitch"
)

//go:embed ../../web/templates/*.html
var templateFS embed.FS

type Deps struct {
	Twitch *twitch.Client
	Tmpl   *template.Template
}

func NewMux(tc *twitch.Client) *http.ServeMux {
	tmpl := template.Must(template.ParseFS(templateFS, "../../web/templates/player.html"))

	deps := &Deps{
		Twitch: tc,
		Tmpl:   tmpl,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", deps.handlePlayerPage)
	mux.HandleFunc("/api/clips", deps.handleClipsAPI)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// In case templates fail at runtime (shouldn’t happen), log once.
	if deps.Tmpl == nil {
		log.Fatal("templates not initialized")
	}

	return mux
}
