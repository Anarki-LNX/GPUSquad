package main

// Starts the server: database, login, certificate, machine and web UI.

import (
	"cmp"
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"kiserver/internal/api"
	"kiserver/internal/auth"
	"kiserver/internal/brand"
	"kiserver/internal/cert"
	"kiserver/internal/core"
	"kiserver/internal/crash"
	"kiserver/internal/host"
	"kiserver/internal/images"
	"kiserver/internal/netcards"
	"kiserver/internal/secret"
	"kiserver/internal/simulation"
	"kiserver/internal/speech"
	"kiserver/internal/store"
	"kiserver/web"
)

// dataDir is where the database lies: set by systemd, otherwise in the home folder.
func dataDir() string {
	if d := os.Getenv("STATE_DIRECTORY"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", brand.Name+"-data")
	}
	return filepath.Join(home, ".local", "share", brand.Name)
}

func openStore(dir string) (*store.Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return store.Open(filepath.Join(dir, "daten.db"))
}

func serve(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := f.String("listen", "127.0.0.1:8090", "Adresse und Port, im Heimnetz zum Beispiel :8443")
	plain := f.String("listen-http", "", "zusätzliche Adresse ohne Verschlüsselung, zeigt nur die Einrichtung des Zertifikats")
	useTLS := f.Bool("tls", false, "verschlüsselt mit eigenem Zertifikat, Pflicht im Heimnetz")
	data := f.String("data", dataDir(), "Ordner für Datenbank und Zertifikat")
	scenario := f.String("simulate", "", "erfundener Rechner statt echter Karten: "+strings.Join(simulation.Scenarios, ", "))
	engine := f.String("engine", "", "Pfad zu llama-server, leer: im Suchpfad suchen")
	models := f.String("models", "", "Ordner mit Modelldateien, leer: Unterordner modelle im Datenordner")
	pictures := f.String("images", "", "Ordner mit sd-cli und dem Unterordner modelle, leer: keine Bilder")
	search := f.String("search", "", "Adresse der eigenen Suche (SearXNG), zum Beispiel http://127.0.0.1:8888")
	installed := f.Bool("installed", false, "nach der Installation: Motor und Terminals sind eigene Dienste")
	login := f.Bool("login", false, "Anmeldung auch bei der Simulation")
	if err := f.Parse(args); err != nil {
		return err
	}
	address, port, err := net.SplitHostPort(*listen)
	if err != nil {
		return fmt.Errorf("ungültige Adresse %q: %w", *listen, err)
	}
	ip := net.ParseIP(address)
	local := address == "localhost" || ip != nil && ip.IsLoopback()
	if !local && !*useTLS {
		return fmt.Errorf("im Heimnetz nur verschlüsselt, bitte mit -tls starten")
	}
	if !local && *scenario != "" && !*login {
		return fmt.Errorf("im Heimnetz nur mit Anmeldung, bitte -login ergänzen")
	}

	s := &api.Server{Web: web.Files(), Secure: *useTLS, Hosts: cert.Hosts, Search: *search}
	if *scenario == "" || *login {
		if s.Store, err = openStore(*data); err != nil {
			return err
		}
		defer s.Store.DB.Close()
		if s.Secrets, err = secret.Open(*data); err != nil {
			return err
		}
		crash.Note(func(where string) {
			if err := s.Store.Log("", "crash", where, ""); err != nil {
				log.Printf("log entry about a crash was not written: %v", err)
			}
		})
		s.Auth = auth.New(s.Store, time.Now)
		code, err := s.Auth.SetupCode()
		if err != nil {
			return err
		}
		if code != "" {
			log.Printf("Noch kein Benutzer. Einrichtungscode: %s", code)
		}
	}
	if *installed {
		s.Power, s.GiveAccount, s.LastBackup = power, giveAccount, lastBackup
		*engine, *models = host.Remote, modelDir
		s.Search = cmp.Or(*search, searchAddress)
	}
	s.PictureDir = filepath.Join(*data, pictureDir)
	switch {
	case *scenario != "":
		s.Power = func(context.Context, string) error { return nil } // an invented computer stays on
		s.Painter = images.Simulated{Step: 400 * time.Millisecond}
		s.Speech = speech.Simulated{Wait: time.Second}
	case *installed:
		s.Painter = images.Remote{Socket: imageSocket}
		s.Speech = speech.Remote{Socket: speechSocket}
	case *pictures != "":
		s.Painter = images.Direct{Dir: *pictures}
	}
	if s.Backend, err = backend(*scenario, s.Store, *engine, *data, *models); err != nil {
		return err
	}
	if *scenario == "" { // a simulated machine must not open real shells
		s.Terminals = localTerminals
		if *installed {
			s.Terminals = personTerminals
		}
	}
	if h, real := s.Backend.(*host.Host); real {
		var hub netcards.Cards
		if *installed {
			hub = netcards.Dial(ctx, cardSocket)
		} else {
			hub = netcards.NewHub(ctx, h.EngineDir())
		}
		if s.Net, err = netcards.New(ctx, s.Store, s.Secrets, hub); err != nil {
			return err
		}
		h.UseNet(s.Net)
		if *installed {
			h.UseFans(filepath.Join(*data, fanFile))
		}
	}
	go s.Backend.Run(ctx)
	var ca *cert.Authority
	if *useTLS {
		if ca, err = cert.Load(*data, brand.Name, cert.Hosts); err != nil {
			return err
		}
	}

	srv := &http.Server{Addr: *listen, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 2 * time.Minute}
	scheme := "http"
	if *useTLS {
		scheme = "https"
		srv.TLSConfig = &tls.Config{GetCertificate: ca.Certificate, MinVersion: tls.VersionTLS12}
		log.Printf("Fingerabdruck des Zertifikats: %s", ca.Fingerprint())
		if *plain != "" {
			go func() {
				setup := &http.Server{Addr: *plain, Handler: certificatePage(ca, port, web.Files()), ReadHeaderTimeout: 5 * time.Second}
				log.Printf("Seite zum Einrichten des Zertifikats: %v", setup.ListenAndServe())
			}()
		}
	}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if srv.Shutdown(end) != nil { // open streams do not end on their own
			srv.Close()
		}
	}()
	log.Printf("%s %s: %s://%s", brand.Name, brand.Version, scheme, *listen)
	if *useTLS {
		err = srv.ListenAndServeTLS("", "")
	} else {
		err = srv.ListenAndServe()
	}
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func backend(scenario string, db *store.Store, engine, data, models string) (core.Backend, error) {
	if scenario != "" {
		return simulation.New(scenario, time.Now)
	}
	if engine == "" {
		found, err := exec.LookPath("llama-server")
		if err != nil {
			log.Print("llama-server wurde nicht gefunden. Karten werden angezeigt, Modelle lassen sich nicht laden. Pfad mit -engine angeben.")
		}
		engine = found
	}
	run := filepath.Join(data, "motor")
	if engine == host.Remote {
		run = motorDir
	}
	return host.New(db, engine, run, cmp.Or(models, filepath.Join(data, "modelle")))
}

// certificatePage helps a new device to trust the server. It is the only thing
// that is available without encryption.
func certificatePage(ca *cert.Authority, port string, ui fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /zertifikat.crt", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="`+brand.Name+`.crt"`)
		w.Write(ca.PEM())
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { // browsers ask for it on their own
		w.Header().Set("Content-Type", "image/x-icon")
		http.ServeFileFS(w, r, ui, "icons/favicon.ico")
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html lang="de"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>%[1]s</title>
<style>body{font:17px/1.5 system-ui;max-width:42rem;margin:2rem auto;padding:0 1rem;color-scheme:light dark}code{word-break:break-all}</style>
<h1>%[1]s auf diesem Gerät einrichten</h1>
<ol><li><a href="/zertifikat.crt">Zertifikat herunterladen</a></li>
<li>Vergleiche den Fingerabdruck mit der Anzeige am Server. Er muss gleich sein:<br><code>%[2]s</code></li>
<li>Android: Einstellungen, Suche nach „CA-Zertifikat“, Datei auswählen. iPhone: Profil installieren, danach unter Info, Zertifikatsvertrauen einschalten. Linux mit Chrome oder Firefox: Einstellungen, Zertifikate, Zertifizierungsstellen, Importieren.</li>
<li><a href="https://%[3]s:%[4]s">Weiter zu %[1]s</a></li></ol>
<p>Danach ist die Verbindung ohne Warnung verschlüsselt. Installiere nur Zertifikate von deinem eigenen Server.</p>`,
			html.EscapeString(brand.Title), ca.Fingerprint(), html.EscapeString(host), html.EscapeString(port))
	})
	return mux
}

func resetPassword(ctx context.Context, args []string) error {
	if done, err := demote(ctx, "reset-password", args); done {
		return err
	}
	f := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	data := f.String("data", dataDir(), "Ordner der Datenbank")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return fmt.Errorf("bitte genau einen Namen angeben")
	}
	s, err := openStore(*data)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	password, err := auth.New(s, time.Now).ResetPassword(f.Arg(0))
	if err != nil {
		return err
	}
	if err := s.Log("", "password_reset", f.Arg(0), "am Gerät"); err != nil {
		return err
	}
	fmt.Printf("Neues Passwort für %s: %s\nBitte nach der Anmeldung ändern.\n", f.Arg(0), password)
	return nil
}

func checkLog(ctx context.Context, args []string) error {
	if done, err := demote(ctx, "check-log", args); done {
		return err
	}
	f := flag.NewFlagSet("check-log", flag.ContinueOnError)
	data := f.String("data", dataDir(), "Ordner der Datenbank")
	if err := f.Parse(args); err != nil {
		return err
	}
	s, err := openStore(*data)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	bad, err := s.VerifyLog()
	if err != nil {
		return err
	}
	if bad != 0 {
		return fmt.Errorf("ab Eintrag %d stimmt das Protokoll nicht mehr", bad)
	}
	fmt.Println("Das Protokoll ist unverändert.")
	return nil
}

// demote runs the same command again under the account of the server when root
// calls it on an installed machine. It reports whether it has done so.
func demote(ctx context.Context, name string, args []string) (bool, error) {
	if os.Getuid() != 0 || !exists(program) {
		return false, nil
	}
	c, err := asServer(ctx, program, append([]string{name}, args...)...)
	if err != nil {
		return true, err
	}
	c.Stdout = os.Stdout
	return true, c.Run()
}
