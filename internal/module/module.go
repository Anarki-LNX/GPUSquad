// Package module knows the functions that can be switched on and off. All of
// them are our own: their descriptions are part of the program, so nobody can
// slip in another one through a folder or the web page.
package module

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
)

//go:embed */modul.json
var files embed.FS

// Text is a short text in both languages of the page.
type Text struct {
	DE string `json:"de"`
	EN string `json:"en"`
}

// Manifest describes a module. What nobody has measured stays nil.
type Manifest struct {
	Schema  int      `json:"schema"`
	ID      string   `json:"id"`
	Version string   `json:"version"`
	Licence string   `json:"lizenz"`
	Name    Text     `json:"name"`
	Short   Text     `json:"kurz"`  // what it is good for
	Data    Text     `json:"daten"` // where the data of a person goes
	Page    string   `json:"seite"` // the menu item that comes and goes with it
	Uses    []string `json:"nutzt"`
	DiskMiB int64    `json:"plattenplatzMiB"`
	RAMMiB  *int64   `json:"ramMiB"`
	VRAMMiB *int64   `json:"vramMiB"`
	Service *Service `json:"dienst"`  // nil: none that is set up with "modul einrichten"
	Files   []File   `json:"dateien"` // what the service consists of
}

// Service is a program of its own behind a private socket.
type Service struct {
	Program  string `json:"programm"` // in the folder of the module
	Role     string `json:"rolle"`    // or a role of GPUSquad that looks after the programs there
	LimitMiB int64  `json:"ramGrenzeMiB"`
	Card     bool   `json:"karte"`     // may compute on graphics cards, all others cannot even see them
	Inner    bool   `json:"innennetz"` // its programs talk over a network that nobody else is in
}

// File is one part of a module. The checksum decides, not where it comes from.
type File struct {
	Name    string `json:"datei"`
	SHA256  string `json:"sha256"`
	Bytes   int64  `json:"bytes"`
	Into    string `json:"ziel"` // file, or folder when it is unpacked
	Unpack  bool   `json:"auspacken"`
	Licence string `json:"lizenz"`
	Credit  Text   `json:"nennung"` // what it is and from whom, licences may demand that
	Source  string `json:"quelle"`  // where "modul sammeln" finds it
}

var (
	goodID      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)
	goodVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	goodPage    = regexp.MustCompile(`^[a-z]+$`)
	goodFile    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	goodPath    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)*$`)
	goodSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	noDash      = regexp.MustCompile(`[;\x{2013}\x{2014}]`)

	goodSource = regexp.MustCompile(`^https://[a-z0-9.-]+(/[A-Za-z0-9._-]+)+$`)

	uses     = []string{"grafikkarte", "eigene-daten", "mikrofon"} // the page has a text for each
	roles    = []string{"speech-service"}                          // commands of this program
	licences = []string{"AGPL-3.0-only", "Apache-2.0", "MIT", "BSD-2-Clause", "BSD-3-Clause"}
	// Models may also have one that is made for works and not for programs.
	modelLicences = append([]string{"CC-BY-4.0"}, licences...)
)

// Parse reads a description and refuses everything that it does not know.
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, err
	}
	if _, err := d.Token(); err != io.EOF {
		return m, errors.New("something follows after the description")
	}
	return m, m.check()
}

func (m Manifest) check() error {
	var bad []error
	need := func(ok bool, what string, args ...any) {
		if !ok {
			bad = append(bad, fmt.Errorf(what, args...))
		}
	}
	need(m.Schema == 1, "schema %d is unknown", m.Schema)
	need(goodID.MatchString(m.ID), "id %q", m.ID)
	need(goodVersion.MatchString(m.Version), "version %q", m.Version)
	need(slices.Contains(licences, m.Licence), "licence %q", m.Licence)
	for name, t := range map[string]Text{"name": m.Name, "kurz": m.Short, "daten": m.Data} {
		for _, s := range []string{t.DE, t.EN} {
			need(strings.TrimSpace(s) != "" && len(s) < 400 && !noDash.MatchString(s), "%s has to be short, in both languages and without dashes", name)
		}
	}
	need(goodPage.MatchString(m.Page), "page %q", m.Page)
	for i, u := range m.Uses {
		need(slices.Contains(uses, u) && !slices.Contains(m.Uses[:i], u), "it uses %q", u)
	}
	need(m.DiskMiB > 0, "size on the disk is missing")
	for _, v := range []*int64{m.RAMMiB, m.VRAMMiB} {
		need(v == nil || *v > 0, "leave out memory that is not known")
	}
	need((m.Service == nil) == (len(m.Files) == 0), "a service needs files, and files a service")
	if m.Service != nil {
		need((m.Service.Program == "") != (m.Service.Role == ""), "either a program or a role")
		need(m.Service.Program == "" || goodPath.MatchString(m.Service.Program), "program %q", m.Service.Program)
		need(m.Service.Role == "" || slices.Contains(roles, m.Service.Role), "role %q", m.Service.Role)
		need(!m.Service.Card || slices.Contains(m.Uses, "grafikkarte"), "people have to know that it uses a card")
		need(m.Service.LimitMiB >= 32 && m.Service.LimitMiB <= 65536, "limit of the memory %d", m.Service.LimitMiB)
	}
	for i, f := range m.Files {
		need(goodFile.MatchString(f.Name) && !slices.ContainsFunc(m.Files[:i], func(o File) bool { return o.Name == f.Name }), "file %q", f.Name)
		need(goodSum.MatchString(f.SHA256), "%s: checksum", f.Name)
		need(f.Bytes > 0, "%s: size", f.Name)
		need(goodPath.MatchString(f.Into), "%s: target %q", f.Name, f.Into)
		need(!f.Unpack || packed(f.Name), "%s: only .tar.gz and .tar.bz2 can be unpacked", f.Name)
		need(slices.Contains(modelLicences, f.Licence), "%s: licence %q", f.Name, f.Licence)
		for _, s := range []string{f.Credit.DE, f.Credit.EN} {
			need(s != "" && len(s) < 200 && !noDash.MatchString(s), "%s: say what it is and from whom, in both languages", f.Name)
		}
		need(goodSource.MatchString(f.Source), "%s: source %q", f.Name, f.Source)
	}
	return errors.Join(bad...)
}

// All are the modules of this program in the order of their folders.
var All = sync.OnceValue(func() []Manifest {
	list := []Manifest{}
	folders, _ := files.ReadDir(".") // embedded
	for _, d := range folders {
		data, err := files.ReadFile(path.Join(d.Name(), "modul.json"))
		if err != nil {
			panic(err)
		}
		m, err := Parse(data)
		if err != nil || m.ID != d.Name() {
			panic(fmt.Sprintf("module %s: %v", d.Name(), err)) // a test looks at every one
		}
		list = append(list, m)
	}
	return list
})

// Find returns the module with this name.
func Find(id string) (Manifest, bool) {
	i := slices.IndexFunc(All(), func(m Manifest) bool { return m.ID == id })
	if i < 0 {
		return Manifest{}, false
	}
	return All()[i], true
}
