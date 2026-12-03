package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/example/thesourcebox-desktop/internal/service"
)

// Settings is the state and native view for the application settings window.
type Settings struct {
	services   *service.Services
	backendURL string
	message    string
}

func NewSettings(s *service.Services) *Settings {
	return &Settings{services: s, backendURL: s.BackendURL()}
}

func (s *Settings) View(c *ui.Context) {
	ui.Column(c).Fill().Padding(24).Gap(14).Children(func() {
		ui.Text(c, "Settings").FontSize(24).Bold()
		ui.Text(c, "Backend service").FontSize(16).Bold()
		ui.Text(c, "Configure the HTTP API base URL used by the application.").FontSize(13)
		ui.TextInput(c, &s.backendURL).Placeholder("https://api.example.com").Label("Backend URL").Width(420)
		if ui.PrimaryButton(c, "Save URL").Clicked() {
			if err := s.services.SetBackendURL(s.backendURL); err != nil {
				s.message = "Save failed: " + err.Error()
			} else if s.backendURL == "" {
				s.message = "Backend URL cleared."
			} else {
				s.message = "Backend URL saved."
			}
		}
		if s.message != "" {
			ui.Text(c, s.message).FontSize(13)
		}
		ui.Divider(c)
		ui.Text(c, "Data sync").FontSize(16).Bold()
		ui.Text(c, "Synchronize application data with the configured backend API.").FontSize(13)
		if ui.PrimaryButton(c, "Incremental sync").Clicked() {
			counts, err := s.services.SyncSourceboxData()
			if err != nil {
				s.message = "Incremental sync failed: " + err.Error()
			} else {
				s.message = fmt.Sprintf("Incremental sync complete: %d actions, %d photos, %d albums.", counts.Actions, counts.Photos, counts.PhotoAlbums)
			}
		}
		if ui.Button(c, "Full sync").Clicked() {
			counts, err := s.services.FullSyncSourceboxData()
			if err != nil {
				s.message = "Full sync failed: " + err.Error()
			} else {
				s.message = fmt.Sprintf("Full sync complete: %d actions, %d photos, %d albums.", counts.Actions, counts.Photos, counts.PhotoAlbums)
			}
		}
	})
}
