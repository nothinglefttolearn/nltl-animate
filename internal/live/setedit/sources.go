package setedit

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// imageExts are the images a folder is searched for, as nltl-animate's form
// finds them.
var imageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}

// Source is somewhere a scene can take images from: a folder beside the Set
// (all its images), or one image.
type Source struct {
	// Name is the folder or the image, relative to the Set.
	Name   string
	Folder bool
	// Images is how many images it holds.
	Images int
	// Globs are what a scene's images list says for it: for a folder, one
	// per kind of image in it, spelled as on disk (faces/*.png,
	// faces/*.JPG), as globs match case.
	Globs []string
}

// Sources are the folders directly in dir that hold images, then the
// images in dir itself. Hidden folders are skipped.
func Sources(dir string) ([]Source, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var folders, files []Source
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if ent.IsDir() {
			exts, n := imageKinds(filepath.Join(dir, name))
			if n == 0 {
				continue
			}
			s := Source{Name: name, Folder: true, Images: n}
			for _, ext := range exts {
				s.Globs = append(s.Globs, escape(name)+"/*"+escape(ext))
			}
			folders = append(folders, s)
			continue
		}
		if imageExts[strings.ToLower(filepath.Ext(name))] {
			files = append(files, Source{Name: name, Images: 1, Globs: []string{escape(name)}})
		}
	}
	return append(folders, files...), nil
}

// imageKinds is the extensions of the images directly in dir, as spelled
// on disk, sorted, and how many images there are.
func imageKinds(dir string) ([]string, int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0
	}
	var exts []string
	n := 0
	for _, ent := range entries {
		ext := filepath.Ext(ent.Name())
		if ent.IsDir() || strings.HasPrefix(ent.Name(), ".") || !imageExts[strings.ToLower(ext)] {
			continue
		}
		n++
		if !slices.Contains(exts, ext) {
			exts = append(exts, ext)
		}
	}
	slices.Sort(exts)
	return exts, n
}

// escape keeps glob characters in a name from matching anything else.
func escape(name string) string {
	var b strings.Builder
	for _, r := range name {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// folderOf is the folder a pattern takes every image of one kind from
// (faces/*.png gives faces), or "".
func folderOf(pattern string) string {
	dir, file := path.Split(pattern)
	if dir == "" || !strings.HasPrefix(file, "*.") || strings.ContainsAny(file[2:], `*?[\`) {
		return ""
	}
	return strings.TrimSuffix(dir, "/")
}

// Picked is which sources a scene's images list takes from, by index, and
// the patterns that aren't a source's (written by hand: kept as they are).
func Picked(images []string, sources []Source) (picked []int, other []string) {
	for _, p := range images {
		i := slices.IndexFunc(sources, func(s Source) bool {
			if s.Folder {
				return folderOf(p) == escape(s.Name)
			}
			return p == s.Globs[0]
		})
		switch {
		case i < 0:
			other = append(other, p)
		case !slices.Contains(picked, i):
			picked = append(picked, i)
		}
	}
	return picked, other
}

// ImagesFor is a scene's images list for the picked sources and the
// patterns written by hand, in the order given.
func ImagesFor(sources []Source, picked []int, other []string) []string {
	var out []string
	for _, i := range picked {
		out = append(out, sources[i].Globs...)
	}
	return append(out, other...)
}

// Drift is a scene that takes images from a folder but leaves some of its
// kinds of image out: the folder has gained, say, .jpg files since the
// scene was written.
type Drift struct {
	Scene   int
	Folder  string
	Missing []string // the globs to add
}

// Drifts are the scenes that leave out images in their folders.
func (e *Editor) Drifts(sources []Source) []Drift {
	var out []Drift
	for i, sc := range e.Scenes() {
		picked, _ := Picked(sc.Images, sources)
		for _, k := range picked {
			s := sources[k]
			if !s.Folder {
				continue
			}
			var missing []string
			for _, g := range s.Globs {
				if !slices.Contains(sc.Images, g) {
					missing = append(missing, g)
				}
			}
			if len(missing) > 0 {
				out = append(out, Drift{Scene: i, Folder: s.Name, Missing: missing})
			}
		}
	}
	return out
}

// FixDrift adds the missing globs to the scene, after its folder's others.
func (e *Editor) FixDrift(d Drift) {
	sc := e.Scene(d.Scene)
	last := -1
	for j, p := range sc.Images {
		if folderOf(p) == escape(d.Folder) {
			last = j
		}
	}
	after := sc
	after.Images = slices.Insert(slices.Clone(sc.Images), last+1, d.Missing...)
	e.UpdateScene(d.Scene, after)
}
