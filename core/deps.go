package core

import (
	"crypto/sha256"
	"os"
)

// Deps is what a page depended on besides its own source, its config,
// custom.css and head hooks, recorded while it rendered. The page renders the
// same again as long as Unchanged says so.
type Deps struct {
	Untracked bool                // see Context.NoCache
	Files     map[string]FileHash // files read, by the name the document gives them
	Images    map[string]bool     // images looked for, by path from Options.Root: whether they were there
	Assets    map[string]string   // hashes in the page's URLs, by path from Options.Root; "" for a file that is not there
	Pages     map[string]PageRef  // pages of the site looked for, by source path
}

// FileHash identifies the content of a file.
type FileHash [sha256.Size]byte

// PageRef is what Options.Pages said about a page.
type PageRef struct {
	URL   string
	Found bool
}

func (d *Deps) file(name string, hash FileHash) {
	if d.Files == nil {
		d.Files = map[string]FileHash{}
	}
	d.Files[name] = hash
}

func (d *Deps) image(file string, found bool) {
	if d.Images == nil {
		d.Images = map[string]bool{}
	}
	d.Images[file] = found
}

func (d *Deps) asset(file, version string) {
	if d.Assets == nil {
		d.Assets = map[string]string{}
	}
	d.Assets[file] = version
}

func (d *Deps) page(key string, pages map[string]string) {
	if d.Pages == nil {
		d.Pages = map[string]PageRef{}
	}
	url, found := pages[key]
	d.Pages[key] = PageRef{url, found}
}

// Unchanged reports whether everything the page depended on is still the same,
// for a render with options o.
func (d *Deps) Unchanged(o Options) bool {
	if d.Untracked {
		return false
	}
	for key, ref := range d.Pages {
		if url, found := o.Pages[key]; found != ref.Found || url != ref.URL {
			return false
		}
	}
	if len(d.Images) > 0 {
		root, err := os.OpenRoot(o.Root)
		if err != nil {
			return false
		}
		defer root.Close()
		for file, found := range d.Images {
			if _, err := root.Stat(file); (err == nil) != found {
				return false
			}
		}
	}
	for file, version := range d.Assets {
		if assetVersion(o.Root, file) != version {
			return false
		}
	}
	files := NewFiles(o)
	for name, hash := range d.Files {
		if f, err := files.File(name); err != nil || f.Hash != hash {
			return false
		}
	}
	return true
}

// NoCache makes an incremental build render the page every time. A block calls
// it when its output depends on anything but its own text and Context.ReadFile:
// the files in a folder, a program's output, the time.
func (c *Context) NoCache() { c.deps.Untracked = true }
