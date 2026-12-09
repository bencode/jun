package messages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/bencode/jun/internal/config"
)

// version is the messages file's format.
const version = 1

// Path is the messages file, beside Jun's configuration.
func Path(configPath string) string { return filepath.Join(filepath.Dir(configPath), "messages.json") }

type document struct {
	Version  int       `json:"version"`
	Last     uint64    `json:"lastMessage"`
	Messages []Message `json:"messages"`
}

// Load reads the messages; none before the file is there. A file that does
// not hold as Check tells is an error.
func Load(path string) (Book, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Book{}, nil
	}
	if err != nil {
		return Book{}, err
	}
	var doc document
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return Book{}, fmt.Errorf("decode %q: %w", path, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Book{}, fmt.Errorf("decode %q: more than one JSON document", path)
	}
	if doc.Version != version {
		return Book{}, fmt.Errorf("%q: version %d is not one Jun knows", path, doc.Version)
	}
	b := Book{Last: doc.Last, Messages: doc.Messages}
	if err := Check(b); err != nil {
		return Book{}, fmt.Errorf("%q: %w", path, err)
	}
	if len(b.Messages) == 0 { // "[]" reads as none
		b.Messages = nil
	}
	return b, nil
}

// Save replaces the file with the book, whole: one cut short by a stop
// leaves the one before.
func Save(path string, b Book) error {
	if err := Check(b); err != nil {
		return err
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "{\n  \"version\": %d,\n  \"lastMessage\": %d,\n  \"messages\": ", version, b.Last)
	if err := config.JSONLines(&buf, b.Messages); err != nil {
		return err
	}
	buf.WriteString("\n}\n")
	return config.WriteFile(path, buf.Bytes())
}

// Archive adds the messages to the archive beside the messages file at
// path, a JSON object a line in the file of the month each was last
// active: archive/messages-2026-12.jsonl.
func Archive(path string, retired []Message) error {
	if len(retired) == 0 {
		return nil
	}
	dir := filepath.Join(filepath.Dir(path), "archive")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	months := map[string]*bytes.Buffer{}
	var order []string
	for _, m := range retired {
		month := Active(m).Local().Format("2006-01")
		if months[month] == nil {
			months[month], order = &bytes.Buffer{}, append(order, month)
		}
		line, err := json.Marshal(m)
		if err != nil {
			return err
		}
		months[month].Write(append(line, '\n'))
	}
	for _, month := range order {
		if err := appendFile(filepath.Join(dir, "messages-"+month+".jsonl"), months[month].Bytes()); err != nil {
			return err
		}
	}
	return nil
}

func appendFile(path string, data []byte) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.Write(data)
	return err
}
