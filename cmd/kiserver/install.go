package main

// Installing, updating, going back and removing. All of it runs as root at the
// machine itself. The web interface can start only one thing here: person-id,
// which makes a new account and never touches an existing one.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"kiserver/installation"
	"kiserver/internal/auth"
	"kiserver/internal/brand"
	"kiserver/internal/secret"
	"kiserver/internal/store"
	"kiserver/internal/terminals"
)

const (
	program   = "/usr/local/bin/" + brand.Name
	previous  = "/usr/local/lib/" + brand.Name + "/vorher"
	incoming  = "/usr/local/lib/" + brand.Name + "/neu"
	unitDir   = "/etc/systemd/system"
	stateDir  = "/var/lib/" + brand.Name
	backupDir = srvDir + "/sicherungen"
	service   = brand.Name + ".service"
	motorUnit = brand.Name + "-motor.service"
	motorUser = brand.Name + "-motor"

	backupTimer = brand.Name + "-sicherung.timer"
)

func needRoot() error {
	if os.Getuid() != 0 {
		return errors.New("bitte mit sudo starten")
	}
	return nil
}

// run executes a system program and shows its message only when it fails.
func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}

// begin starts a service, also when it has failed often shortly before and
// systemd would refuse.
func begin(verb, unit string) error {
	exec.Command("systemctl", "reset-failed", unit).Run() // fails when nothing has failed
	return run("systemctl", verb, unit)
}

func ask(question string) bool {
	fmt.Print(question + " Zum Bestätigen ja eintippen: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n') // no answer means no
	return strings.TrimSpace(line) == "ja"
}

func copyFile(from, to string, mode os.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	// Write next to it and rename: a running program is never half overwritten.
	out, err := os.OpenFile(to+".neu", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := errors.Join(out.Sync(), out.Close(), os.Chmod(to+".neu", mode)); err != nil {
		return err
	}
	return os.Rename(to+".neu", to)
}

func ensureUser(name, home string) error {
	if _, err := user.Lookup(name); err == nil {
		return nil
	}
	return run("useradd", "--system", "--user-group", "--home-dir", home, "--no-create-home", "--shell", "/usr/bin/nologin", name)
}

// install sets everything up or updates an existing installation. When a step of
// the new version fails, everything goes back to the old one.
func install(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) > 0 {
		return errors.New("install kennt keine Optionen")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("systemd läuft hier nicht, ohne geht es nicht")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	update := exists(program)
	if update && self == program {
		return fmt.Errorf("bitte die neue Programmdatei starten, nicht %s", program)
	}
	fmt.Println("1. Benutzer und Ordner")
	if err := errors.Join(ensureUser(brand.Name, stateDir), ensureUser(motorUser, "/")); err != nil {
		return err
	}
	if err := folders(); err != nil {
		return err
	}
	// First to a folder of root, so that the account of the server can start it.
	if err := copyFile(self, incoming, 0o755); err != nil {
		return err
	}
	texts, err := unitTexts()
	if err != nil {
		return err
	}
	different := func(name string) bool {
		old, _ := os.ReadFile(filepath.Join(unitDir, name)) // empty when it is new
		return string(old) != texts[name]
	}
	// Models keep running unless their own part has changed.
	new := parts{Cards: different(cardUnit) || stale(cardDir, cardPart), Engine: different(motorUnit) || stale(motorDir, motorPart),
		Down: notRunning(fanUnit, cardUnit, motorUnit, imageEntry(unitDir))}
	var copyPath string
	if update {
		fmt.Println("2. Sicherung des alten Standes")
		copyPath = freshName("vor-update.db")
		if err := fromServer(ctx, incoming, copyPath, "state-get", "daten.db"); err != nil {
			return err
		}
		fmt.Println("   " + copyPath)
		if lost, err := new.unloads(copyPath); err != nil {
			fmt.Println("   Geladene Modelle ließen sich nicht feststellen:", err)
		} else if len(lost) > 0 {
			fmt.Println("   Dieses Update startet den Rechenteil neu. Dabei wird entladen: " + strings.Join(lost, ", "))
			if !ask("   Du kannst auch abbrechen und es später einspielen.") {
				return errors.Join(errors.New("abgebrochen, es läuft alles weiter wie vorher"), os.Remove(incoming))
			}
		} else {
			fmt.Println("   Dieses Update entlädt kein Modell.")
		}
		if err := errors.Join(copyFile(program, previous, 0o755), keepUnits(unitDir, powerRule, oldUnits, new)); err != nil {
			return err
		}
	}
	if err := switchOver(ctx, texts, new); err != nil {
		if !update {
			return fmt.Errorf("%w\nMehr dazu: journalctl -u %s", err, service)
		}
		fmt.Println("   Das hat nicht geklappt. Ich gehe zum alten Stand zurück.")
		if back := goBack(ctx, copyPath); back != nil {
			return errors.Join(err, back)
		}
		return fmt.Errorf("das Update wurde zurückgenommen, die alte Version läuft wieder: %w", err)
	}
	if !exists(engineBin) {
		fmt.Printf("\nEs fehlt noch der Motor: sudo %s engine-add ORDNER_MIT_LLAMA_SERVER\n", brand.Name)
	}
	refreshPersons(ctx)
	host, _ := os.Hostname() // only for the hint
	fmt.Printf("\nFertig. Im Browser öffnen: http://%s:8090\nDort steht, wie dein Gerät dem Zertifikat vertraut. Einrichtungscode anzeigen: sudo journalctl -u %s | grep -i code\nLäuft eine Firewall, gib die Anschlüsse 8443 und 8090 nur für das Heimnetz frei.\n", host, service)
	return nil
}

// switchOver puts the new version in place and starts it. After an error the
// caller goes back as a whole.
func switchOver(ctx context.Context, texts map[string]string, new parts) error {
	fmt.Println("3. Programm und Dienste")
	if err := os.Rename(incoming, program); err != nil {
		return err
	}
	if err := errors.Join(credential(), writeUnits(texts)); err != nil {
		return err
	}
	if err := run("systemctl", "enable", service, motorUnit, imageGate, fanUnit, cardUnit); err != nil {
		return err
	}
	// Before there was a socket, painting started with the computer.
	if err := os.Remove(filepath.Join(unitDir, "multi-user.target.wants", imageUnit)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := run("systemctl", "enable", "--now", backupTimer); err != nil {
		return err
	}
	if new.Cards {
		if err := begin("restart", cardUnit); err != nil {
			return err
		}
	}
	if err := begin("restart", service); err != nil {
		return err
	}
	fmt.Println("4. Prüfen, ob der Server antwortet")
	if err := healthy(ctx); err != nil {
		return err
	}
	return startRest(new)
}

// startRest starts the parts that need no answering server.
func startRest(new parts) error {
	images, begun := imageEntry(unitDir), []string{fanUnit}
	if new.Cards {
		begun = append(begun, cardUnit) // already started, only looked at
	}
	if new.Engine && exists(engineBin) {
		begun = append(begun, motorUnit)
	}
	if exists(imageDir) {
		begun = append(begun, images)
	}
	for _, unit := range begun {
		var err error
		switch unit {
		case cardUnit:
		case images:
			err = startImages()
		default:
			err = begin("restart", unit)
		}
		if err != nil {
			return err
		}
	}
	before := strings.Fields(new.Down)
	if slices.Contains(before, imageUnit) { // the same thing in the version before
		before = append(before, imageGate)
	}
	time.Sleep(3 * time.Second) // one that cannot run ends at once
	for _, unit := range begun {
		if err := run("systemctl", "is-active", unit); err != nil && !slices.Contains(before, unit) {
			return fmt.Errorf("%s läuft nicht: %w", unit, err)
		} else if err != nil {
			fmt.Printf("   Hinweis: %s läuft nicht, das war schon vorher so.\n", unit)
		}
	}
	return nil
}

func folders() error {
	owner := func(path, name string, mode os.FileMode) error {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
		return errors.Join(run("chown", name+":"+name, path), os.Chmod(path, mode))
	}
	err := errors.Join(owner(srvDir, "root", 0o755), owner(srvDir+"/projekte", "root", 0o755), owner(srvDir+"/motoren", "root", 0o755),
		owner(srvDir+"/themes", "root", 0o755), owner(moduleDir, "root", 0o755),
		owner(modelDir, brand.Name, 0o755), owner(backupDir, "root", 0o700))
	os.Remove(srvDir + "/plugins") // the name before module, never used. Stays when somebody has put something there
	text, readErr := installation.Files.ReadFile("LIESMICH.md")
	if err := errors.Join(err, readErr); err != nil {
		return err
	}
	return os.WriteFile(srvDir+"/LIESMICH.md", text, 0o644)
}

const credentialFile = "/etc/credstore.encrypted/" + brand.Name + "-geheim"

// credential creates the key for stored API keys once. systemd binds it to this
// computer. It is not part of backups: on other hardware the API keys have to
// be entered again.
func credential() error {
	if exists(credentialFile) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(credentialFile), 0o700); err != nil {
		return err
	}
	c := exec.Command("systemd-creds", "encrypt", "--name=geheim", "-", credentialFile)
	c.Stdin = bytes.NewReader(secret.NewKey())
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("systemd-creds: %w\n%s", err, out)
	}
	return nil
}

// unitTexts are the service files of this version by their names.
func unitTexts() (map[string]string, error) {
	server, err := user.Lookup(brand.Name)
	if err != nil {
		return nil, err
	}
	names, err := fs.Glob(installation.Files, "*.*")
	if err != nil {
		return nil, err
	}
	texts := map[string]string{}
	for _, name := range names {
		if !slices.Contains(kinds, filepath.Ext(name)) {
			continue
		}
		text, err := installation.Files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		texts[name] = strings.ReplaceAll(string(text), "@UID@", server.Uid)
	}
	return texts, nil
}

func writeUnits(texts map[string]string) error {
	for name, text := range texts {
		if err := os.WriteFile(filepath.Join(unitDir, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	// The right to restart and switch off, only where polkit exists.
	if exists(filepath.Dir(powerRule)) {
		text, err := installation.Files.ReadFile(brand.Name + "-strom.rules")
		if err != nil {
			return err
		}
		if err := os.WriteFile(powerRule, text, 0o644); err != nil {
			return err
		}
	}
	return run("systemctl", "daemon-reload")
}

const powerRule = "/etc/polkit-1/rules.d/49-" + brand.Name + ".rules"

// healthy waits until the server answers over HTTPS. The certificate is its own
// and only this computer is asked, so it is not checked here.
func healthy(ctx context.Context) error {
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	var last error
	for range 30 {
		res, err := c.Get("https://127.0.0.1:8443/api/v1/info")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
			err = errors.New(res.Status)
		}
		last = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("der Server antwortet nicht: %w", last)
}

// goBack brings back everything that belongs to the previous version: program,
// service files, database. Parts that the update had started again start again.
func goBack(ctx context.Context, databaseCopy string) error {
	if err := run("systemctl", "stop", service); err != nil {
		return err
	}
	// Pictures from after the copy would be deleted by an older version. The way
	// back must work without this too: the newer program may be the broken one.
	if err := setAside(ctx, databaseCopy); err != nil {
		fmt.Println("Hinweis: Neuere Bilder konnten nicht beiseitegelegt werden:", err)
	}
	if err := copyFile(previous, program, 0o755); err != nil {
		return err
	}
	texts, err := unitTexts()
	if err != nil {
		return err
	}
	known := slices.Collect(maps.Keys(texts))
	if err := endAll(noTemplates(unknownBefore(oldUnits, known)), run); err != nil {
		return err
	}
	old, err := unitsBack(unitDir, powerRule, oldUnits, known)
	if err != nil {
		return err
	}
	if err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if imageEntry(unitDir) == imageUnit {
		if err := run("systemctl", "enable", imageUnit); err != nil {
			return err
		}
	}
	if err := toServer(ctx, databaseCopy, "daten.db"); err != nil {
		return err
	}
	if old.Cards && exists(filepath.Join(unitDir, cardUnit)) {
		if err := begin("restart", cardUnit); err != nil {
			return err
		}
	}
	if err := begin("start", service); err != nil {
		return err
	}
	return errors.Join(healthy(ctx), startRest(old))
}

func setAside(ctx context.Context, databaseCopy string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	f, err := os.Open(databaseCopy)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := asServer(ctx, program, "state-aside")
	if err != nil {
		return err
	}
	c.Stdin = f
	return c.Run()
}

// Everything in the folder of the server is done under its account. Root only
// handles files in folders that belong to root: whoever controls the server
// could otherwise put links there and let root write anywhere.

func asServer(ctx context.Context, bin string, args ...string) (*exec.Cmd, error) {
	u, err := user.Lookup(brand.Name)
	if err != nil {
		return nil, err
	}
	uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
	gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, bin, args...)
	c.Dir, c.Env, c.Stderr = "/", []string{"PATH=/usr/bin", "STATE_DIRECTORY=" + stateDir}, os.Stderr
	c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	return c, nil
}

// fromServer writes the output of a command of the server account to a new file.
func fromServer(ctx context.Context, bin, target string, args ...string) error {
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := asServer(ctx, bin, args...)
	if err != nil {
		return err
	}
	c.Stdout = f
	if err := c.Run(); err != nil {
		return errors.Join(fmt.Errorf("%s: %w", strings.Join(args, " "), err), os.Remove(target))
	}
	return f.Sync()
}

// toServer replaces a file of the server. The server must be stopped.
func toServer(ctx context.Context, from, name string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := asServer(ctx, program, "state-put", name)
	if err != nil {
		return err
	}
	c.Stdin = f
	return c.Run()
}

// stateFiles are the files that belong into a backup, with their rights.
var stateFiles = map[string]os.FileMode{"daten.db": 0o600, "authority.crt": 0o644, "authority.key": 0o600}

// stateGet writes a file of the server to the output. The database is copied
// consistently and without bringing it to a new version.
func stateGet(ctx context.Context, args []string) error {
	if len(args) == 1 && args[0] == pictureFile && os.Getuid() != 0 {
		return packPictures(filepath.Join(dataDir(), pictureDir), os.Stdout)
	}
	if len(args) != 1 || stateFiles[args[0]] == 0 || os.Getuid() == 0 {
		return errors.New("nur für die Sicherung")
	}
	path := filepath.Join(dataDir(), args[0])
	if args[0] == "daten.db" {
		work, err := os.MkdirTemp(dataDir(), "kopie-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(work)
		if err := store.Dump(ctx, path, work+"/daten.db"); err != nil {
			return err
		}
		path = work + "/daten.db"
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(os.Stdout, f)
	return err
}

func statePut(_ context.Context, args []string) error {
	if len(args) == 1 && args[0] == pictureFile && os.Getuid() != 0 {
		return unpackPictures(filepath.Join(dataDir(), pictureDir), os.Stdin)
	}
	if len(args) != 1 || stateFiles[args[0]] == 0 || os.Getuid() == 0 {
		return errors.New("nur für die Rücksicherung")
	}
	target := filepath.Join(dataDir(), args[0])
	f, err := os.CreateTemp(dataDir(), "neu-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone after the rename
	if _, err := io.Copy(f, os.Stdin); err != nil {
		return err
	}
	if err := errors.Join(f.Chmod(stateFiles[args[0]]), f.Sync(), f.Close()); err != nil {
		return err
	}
	if args[0] == "daten.db" {
		for _, extra := range []string{"-wal", "-shm"} { // belong to the old file
			if err := os.Remove(target + extra); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return os.Rename(f.Name(), target)
}

// freshName returns a name with the time that no other backup uses. Two backups
// in the same second must never replace each other.
func freshName(end string) string {
	for {
		base := filepath.Join(backupDir, time.Now().Format("2006-01-02_15-04-05"))
		if taken, _ := filepath.Glob(base + "*"); len(taken) == 0 { // the pattern is valid
			return base + "_" + end
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func backup(ctx context.Context, _ []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	archive := freshName("sicherung.tar.gz")
	if err := makeBackup(ctx, archive); err != nil {
		return err
	}
	fmt.Printf("Sicherung: %s\nSie enthält Benutzer, Chats, Bilder, Zertifikat und Projekte. API-Schlüssel von Anbietern sind auf einem anderen Rechner nicht lesbar und müssen dort neu eingetragen werden. Kopiere die Datei auf ein anderes Gerät, sonst hilft sie bei einem Plattenschaden nicht.\n", archive)
	return nil
}

func makeBackup(ctx context.Context, archive string) error {
	work, err := os.MkdirTemp(backupDir, "arbeit-") // belongs to root
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	state := filepath.Join(work, stateDir)
	if err := os.MkdirAll(state, 0o700); err != nil {
		return err
	}
	for name := range stateFiles {
		if err := fromServer(ctx, program, filepath.Join(state, name), "state-get", name); err != nil {
			return err
		}
	}
	if err := fromServer(ctx, program, filepath.Join(state, pictureFile), "state-get", pictureFile); err != nil {
		return err
	}
	// Models are too large and can be downloaded again, so only their names.
	models, _ := filepath.Glob(modelDir + "/*.gguf") // the pattern is valid
	var names strings.Builder
	for _, m := range models {
		fmt.Fprintf(&names, "%q\n", filepath.Base(m))
	}
	if err := os.WriteFile(work+"/modelle.txt", []byte(names.String()), 0o600); err != nil {
		return err
	}
	if err := run("tar", "--create", "--gzip", "--file", archive, "--acls", "--xattrs", "--one-file-system",
		"--directory", work, "modelle.txt", strings.TrimPrefix(stateDir, "/"), "--directory", "/", strings.TrimPrefix(srvDir, "/")+"/projekte"); err != nil {
		return err
	}
	return os.Chmod(archive, 0o600)
}

func restore(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) != 1 || !exists(args[0]) {
		return errors.New("bitte die Sicherungsdatei angeben")
	}
	if !ask("Benutzer, Chats und Projekte werden durch den Stand der Sicherung ersetzt. Der jetzige Stand wird vorher gesichert, die jetzigen Projekte werden daneben aufgehoben.") {
		return errors.New("abgebrochen, nichts wurde geändert")
	}
	if exists(stateDir + "/daten.db") {
		if err := backup(ctx, nil); err != nil {
			return err
		}
	}
	// Unpacked into a new folder that only root can enter, then exchanged as a
	// whole. Nothing is ever written through a folder of a person.
	work, err := os.MkdirTemp(srvDir, ".zurueck-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := run("tar", "--extract", "--gzip", "--file", args[0], "--directory", work, "--acls", "--xattrs", "--same-owner", "--no-overwrite-dir"); err != nil {
		return err
	}
	files, err := checkRestored(work)
	if err != nil {
		return fmt.Errorf("%w, nichts wurde geändert", err)
	}
	if err := run("systemctl", "stop", service); err != nil {
		return err
	}
	// From here on every failure puts back what was there and starts it again.
	before := filepath.Join(work, "vorher") // belongs to root, like work
	kept, err := keepState(ctx, before)
	if err != nil {
		return errors.Join(err, begin("start", service))
	}
	aside := srvDir + "/projekte.vor-" + time.Now().Format("2006-01-02_15-04-05")
	back := func(err error) error {
		fmt.Println("Das hat nicht geklappt. Der Stand von vorher kommt zurück.")
		err = errors.Join(err, run("systemctl", "stop", service))
		for _, name := range kept {
			err = errors.Join(err, toServer(ctx, filepath.Join(before, name), name))
		}
		if exists(aside) {
			err = errors.Join(err, os.RemoveAll(restoredProjects(work)))
			if exists(srvDir + "/projekte") {
				err = errors.Join(err, os.Rename(srvDir+"/projekte", restoredProjects(work)))
			}
			err = errors.Join(err, os.Rename(aside, srvDir+"/projekte"))
		}
		return errors.Join(err, begin("start", service))
	}
	for _, name := range files {
		if err := toServer(ctx, filepath.Join(work, stateDir, name), name); err != nil {
			return back(err)
		}
	}
	if err := os.Rename(srvDir+"/projekte", aside); err != nil {
		return back(err)
	}
	if err := os.Rename(restoredProjects(work), srvDir+"/projekte"); err != nil {
		return back(err)
	}
	if err := errors.Join(os.Chown(srvDir+"/projekte", 0, 0), os.Chmod(srvDir+"/projekte", 0o755), begin("start", service)); err != nil {
		return back(err)
	}
	if err := healthy(ctx); err != nil {
		return back(err)
	}
	fmt.Printf("Zurückgesichert. Die Projekte von vorher liegen in %s", aside)
	if slices.Contains(files, pictureFile) {
		fmt.Printf(", die Bilder von vorher in %s im Ordner %s.vor- mit der Uhrzeit", stateDir, pictureDir)
	}
	fmt.Println(".")
	return nil
}

func restoredProjects(work string) string { return filepath.Join(work, srvDir, "projekte") }

// checkRestored looks at an unpacked backup before anything is stopped, and
// returns the files for the server. Backups from before had no pictures.
func checkRestored(work string) ([]string, error) {
	if info, err := os.Lstat(restoredProjects(work)); err != nil || !info.IsDir() {
		return nil, errors.New("in der Datei fehlen die Projekte")
	}
	names := []string{}
	for name := range stateFiles {
		if info, err := os.Lstat(filepath.Join(work, stateDir, name)); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("in der Sicherung fehlt %s", name)
		}
		names = append(names, name)
	}
	if err := store.Check(filepath.Join(work, stateDir, "daten.db")); err != nil {
		return nil, fmt.Errorf("die Datenbank in der Sicherung ist nicht lesbar: %w", err)
	}
	pictures := filepath.Join(work, stateDir, pictureFile)
	info, err := os.Lstat(pictures)
	if errors.Is(err, os.ErrNotExist) {
		return names, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("die Bilder in der Sicherung sind keine normale Datei")
	}
	if err := checkPictures(pictures); err != nil {
		return nil, err
	}
	return append(names, pictureFile), nil
}

// keepState copies what the server has now into a folder of root. On a new
// computer there may be nothing yet.
func keepState(ctx context.Context, dir string) ([]string, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	if !exists(stateDir + "/daten.db") {
		return nil, nil
	}
	kept := []string{}
	for _, name := range append(slices.Collect(maps.Keys(stateFiles)), pictureFile) {
		if err := fromServer(ctx, program, filepath.Join(dir, name), "state-get", name); err != nil {
			return nil, err
		}
		kept = append(kept, name)
	}
	return kept, nil
}

func rollback(ctx context.Context, _ []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if !exists(previous) {
		return errors.New("es gibt keine ältere Version")
	}
	copies, _ := filepath.Glob(backupDir + "/*_vor-update.db") // the pattern is valid, sorted by date
	if len(copies) == 0 {
		return errors.New("die Datenbank von vor dem Update fehlt")
	}
	if !ask("Zurück zur vorigen Version. Alles, was seit dem Update in Chats und Einstellungen dazukam, geht dabei verloren.") {
		return errors.New("abgebrochen, nichts wurde geändert")
	}
	if err := goBack(ctx, copies[len(copies)-1]); err != nil {
		return err
	}
	refreshPersons(ctx)
	fmt.Println("Die vorige Version läuft wieder.")
	return nil
}

func uninstall(_ context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	f := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	all := f.Bool("alles", false, "auch Projekte, Modelle, Chats und Sicherungen löschen")
	if err := f.Parse(args); err != nil {
		return err
	}
	question := "Programm und Dienste werden entfernt, offene Terminals beendet. Projekte, Modelle und Chats bleiben."
	if *all {
		question = "ALLES wird endgültig gelöscht: " + srvDir + " mit Projekten, Modellen und Sicherungen und " + stateDir + " mit Benutzern und Chats. Das lässt sich nicht rückgängig machen."
	}
	if !ask(question) {
		return errors.New("abgebrochen, nichts wurde entfernt")
	}
	names, err := ownUnits(unitDir)
	if err != nil {
		return err
	}
	if err := endAll(toStop(unitDir, names), run); err != nil {
		return fmt.Errorf("%w\nEs wurde noch nichts gelöscht, du kannst es noch einmal versuchen", err)
	}
	paths := []string{program, previous, powerRule}
	for _, name := range names {
		paths = append(paths, filepath.Join(unitDir, name))
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if *all {
		if err := errors.Join(os.RemoveAll(srvDir), os.RemoveAll(stateDir), os.RemoveAll(credentialFile), run("userdel", brand.Name), run("userdel", motorUser)); err != nil {
			return err
		}
		fmt.Println("Alles entfernt. Linux-Konten von Personen sind geblieben, sie gehören nicht nur diesem Programm.")
		return nil
	}
	exec.Command("systemctl", "reset-failed").Run() // forgets the removed services
	fmt.Printf("Entfernt. Deine Daten liegen weiter in %s und %s.\n", srvDir, stateDir)
	return nil
}

var accountName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// person gives somebody a Linux account for terminals, projects and agents.
func person(_ context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New("Aufruf: person NAME [KONTO]. Ohne Konto wird ein neues angelegt: ki-NAME")
	}
	account := accountFor(args[0])
	if len(args) == 2 {
		account = args[1]
	}
	if !accountName.MatchString(account) {
		return fmt.Errorf("%q ist kein gültiger Kontoname, bitte einen als zweites Wort angeben", account)
	}
	u, err := user.Lookup(account)
	if err == nil && len(args) == 1 {
		return fmt.Errorf("das Konto %[1]s gibt es schon. Soll %[2]s es wirklich bekommen, dann: person %[2]s %[1]s", account, args[0])
	}
	if err != nil {
		if len(args) == 2 {
			return fmt.Errorf("das Konto %s gibt es nicht", account)
		}
		if err := run("useradd", "--create-home", "--shell", "/bin/bash", account); err != nil {
			return err
		}
		if err := run("chmod", "700", "/home/"+account); err != nil {
			return err
		}
		if u, err = user.Lookup(account); err != nil {
			return err
		}
	}
	if u.Uid == "0" {
		return errors.New("root ist nicht erlaubt")
	}
	c, err := asServer(context.Background(), program, "account-set", args[0], account)
	if err != nil {
		return err
	}
	if err := c.Run(); err != nil {
		return fmt.Errorf("Person %s: %w. Lege sie zuerst in der Oberfläche an", args[0], err)
	}
	projects := srvDir + "/projekte/" + account
	if err := errors.Join(os.MkdirAll(projects, 0o700), run("chown", account+":", projects), os.Chmod(projects, 0o700)); err != nil {
		return err
	}
	if err := run("systemctl", "enable", "--now", brand.Name+"-person@"+u.Uid+".service"); err != nil {
		return err
	}
	fmt.Printf("%s arbeitet jetzt unter dem Linux-Konto %s. Terminals sind frei, sobald auch das Recht dafür gesetzt ist.\n", args[0], account)
	return nil
}

var notInAccount = regexp.MustCompile(`[^a-z0-9]+`)

// accountFor makes the name of a new account from the name of a person.
func accountFor(name string) string {
	s := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss").Replace(strings.ToLower(name))
	s = strings.Trim(notInAccount.ReplaceAllString(s, "-"), "-")
	return "ki-" + strings.Trim(s[:min(len(s), 24)], "-")
}

// personID is started by the server through systemd when an admin ticks the
// right for terminals. It only gets a number, so nothing from outside reaches a
// command of root, and person refuses accounts that exist already.
func personID(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New("bitte die Nummer der Person angeben")
	}
	if _, err := strconv.ParseUint(args[0], 10, 31); err != nil {
		return errors.New("das ist keine Nummer")
	}
	c, err := asServer(ctx, program, "account-name", args[0])
	if err != nil {
		return err
	}
	name, err := c.Output()
	if err != nil {
		return err
	}
	return person(ctx, []string{strings.TrimSpace(string(name))})
}

// nameFor runs under the account of the server. It names a person who may
// use terminals and has no account yet.
func nameFor(_ context.Context, args []string) error {
	s, err := openStore(dataDir())
	if err != nil {
		return err
	}
	defer s.DB.Close()
	users, err := auth.New(s, time.Now).Users()
	if err != nil {
		return err
	}
	for _, u := range users {
		if len(args) == 1 && strconv.FormatInt(u.ID, 10) == args[0] && u.Terminal && u.Account == "" {
			fmt.Println(u.Name)
			return nil
		}
	}
	return errors.New("diese Person gibt es nicht, sie hat schon ein Konto oder darf keine Terminals öffnen")
}

// personSystem lets an admin open terminals under their real account, where sudo
// asks for its password. Only root can allow it, never the page.
func personSystem(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) != 2 {
		return errors.New("Aufruf: person-system NAME KONTO. Mit - als Konto wird es wieder abgeschaltet")
	}
	account := args[1]
	var u *user.User
	if account == "-" {
		account = ""
	} else {
		var err error
		if u, err = user.Lookup(account); err != nil {
			return fmt.Errorf("das Konto %s gibt es nicht", account)
		}
		if uid, err := strconv.Atoi(u.Uid); err != nil || uid < 1000 || strings.HasPrefix(account, "ki-") {
			return errors.New("bitte das normale Konto der Person angeben, nicht root, keinen Dienst und kein ki-Konto")
		}
	}
	c, err := asServer(ctx, program, "system-set", args[0], account)
	if err != nil {
		return err
	}
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w. Die Person muss es geben und sie muss Admin sein", args[0], err)
	}
	if account == "" {
		fmt.Printf("%s kann keine System-Terminals mehr öffnen.\n", args[0])
		return nil
	}
	if err := run("systemctl", "enable", "--now", brand.Name+"-person@"+u.Uid+".service"); err != nil {
		return err
	}
	fmt.Printf("%s kann jetzt Terminals als %s öffnen. sudo fragt darin nach dem Passwort dieses Kontos.\n", args[0], account)
	return nil
}

func systemSet(_ context.Context, args []string) error {
	if len(args) != 2 || os.Getuid() == 0 {
		return errors.New("bitte den Befehl person-system benutzen")
	}
	s, err := openStore(dataDir())
	if err != nil {
		return err
	}
	defer s.DB.Close()
	if err := auth.New(s, time.Now).SetSystem(args[0], args[1]); err != nil {
		return err
	}
	return s.Log("", "system_set", args[0], args[1])
}

// refreshPersons restarts the services of people that have nothing open, so
// that they run the new version. Open work is never ended by an update.
func refreshPersons(ctx context.Context) {
	links, _ := filepath.Glob(unitDir + "/multi-user.target.wants/" + brand.Name + "-person@*.service") // the pattern is valid
	for _, l := range links {
		unit := filepath.Base(l)
		uid, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(unit, brand.Name+"-person@"), ".service"), 10, 32)
		if err != nil {
			continue
		}
		ask, cancel := context.WithTimeout(ctx, 3*time.Second)
		list, err := terminals.Client{Socket: fmt.Sprintf("/run/%s-person/%d/terminals.sock", brand.Name, uid), UID: uint32(uid)}.List(ask)
		cancel()
		if err == nil && slices.ContainsFunc(list, func(t terminals.Info) bool { return t.Alive }) {
			fmt.Printf("   %s hat offene Terminals und läuft bis zum nächsten Neustart mit der alten Version weiter.\n", unit)
			continue
		}
		if err := begin("restart", unit); err != nil {
			fmt.Printf("   %v\n", err)
		}
	}
}

// accountSet runs under the account of the server, called by person.
func accountSet(_ context.Context, args []string) error {
	if len(args) != 2 || os.Getuid() == 0 {
		return errors.New("bitte den Befehl person benutzen")
	}
	s, err := openStore(dataDir())
	if err != nil {
		return err
	}
	defer s.DB.Close()
	if err := auth.New(s, time.Now).SetAccount(args[0], args[1]); err != nil {
		return err
	}
	return s.Log("", "account_set", args[0], args[1])
}

// onlyInside refuses links that lead out of the folder: they could make
// protected files of this computer readable.
func onlyInside(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil || !strings.HasPrefix(real, dir+"/") {
			return fmt.Errorf("%s ist ein Verweis nach außerhalb", filepath.Base(path))
		}
		return nil
	})
}

// engineAdd copies a llama.cpp build next to the older ones and uses it.
func engineAdd(ctx context.Context, args []string) error {
	if err := needRoot(); err != nil {
		return err
	}
	if len(args) != 1 || !exists(filepath.Join(args[0], "llama-server")) {
		return errors.New("bitte den Ordner angeben, in dem llama-server liegt")
	}
	base := srvDir + "/motoren"
	target := filepath.Join(base, time.Now().Format("2006-01-02_15-04-05"))
	if err := run("cp", "--recursive", "--no-dereference", "--no-preserve=ownership", args[0], target); err != nil {
		return err
	}
	if err := onlyInside(target); err != nil {
		return errors.Join(err, os.RemoveAll(target))
	}
	if err := run("chmod", "-R", "u=rwX,go=rX", target); err != nil {
		return err
	}
	// The program is foreign, so it is tried under the account that will run it.
	test := exec.CommandContext(ctx, "runuser", "--user", motorUser, "--", "/usr/bin/env", "-i", "LD_LIBRARY_PATH="+target, "HOME=/", target+"/llama-server", "--version")
	if out, err := test.CombinedOutput(); err != nil {
		os.RemoveAll(target)
		return fmt.Errorf("dieser Motor startet nicht, es bleibt beim alten: %w\n%s", err, out)
	}
	old, _ := os.Readlink(base + "/aktuell") // empty when it is the first one
	use := func(path string) error {
		if err := os.Symlink(path, base+"/aktuell.neu"); err != nil {
			return err
		}
		return errors.Join(os.Rename(base+"/aktuell.neu", base+"/aktuell"), begin("restart", motorUnit))
	}
	if err := use(target); err != nil {
		return err
	}
	for range 40 {
		if exists(motorDir + "/motor.sock") {
			fmt.Printf("Der neue Motor läuft: %s\n", target)
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	if old == "" {
		return fmt.Errorf("der Motor antwortet nicht, siehe journalctl -u %s", motorUnit)
	}
	return errors.Join(errors.New("der neue Motor antwortet nicht, der alte läuft wieder"), use(old))
}
