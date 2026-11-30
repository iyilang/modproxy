package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/mod/sumdb/note"
	"golang.org/x/mod/sumdb/tlog"
)

func TestVerify(t *testing.T) {
	sk, vk, err := note.GenerateKey(rand.Reader, origin)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := note.NewSigner(sk)
	if err != nil {
		t.Fatal(err)
	}
	var hashes []tlog.Hash
	reader := tlog.HashReaderFunc(func(indexes []int64) ([]tlog.Hash, error) {
		result := make([]tlog.Hash, 0, len(indexes))
		for _, i := range indexes {
			if i < 0 || i >= int64(len(hashes)) {
				return nil, fmt.Errorf("missing hash %d", i)
			}
			result = append(result, hashes[i])
		}
		return result, nil
	})
	var records [][]byte
	var roots []tlog.Tree
	for i := range 64 {
		record := []byte(fmt.Sprintf("example.com/pkg v1.%d.0 h2:%064d\nexample.com/pkg v1.%d.0/iyi.mod h2:%064d\n", i, i, i, i))
		records = append(records, record)
		next, err := tlog.StoredHashes(int64(i), record, reader)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, next...)
		root, err := tlog.TreeHash(int64(i+1), reader)
		if err != nil {
			t.Fatal(err)
		}
		roots = append(roots, tlog.Tree{N: int64(i + 1), Hash: root})
	}
	signed := func(tree tlog.Tree) []byte {
		b, err := note.Sign(&note.Note{Text: fmt.Sprintf("%s\n%d\n%s\n", origin, tree.N, tree.Hash)}, signer)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var tile []byte
	for i := range 64 {
		tile = append(tile, hashes[tlog.StoredHashIndex(0, int64(i))][:]...)
	}
	lookup, err := tlog.FormatRecord(3, records[3])
	if err != nil {
		t.Fatal(err)
	}
	lookup = append(lookup, signed(roots[31])...)
	tampered := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Write(signed(roots[63]))
		case "/lookup/example.com/pkg@v1.3.0":
			w.Write(lookup)
		case "/tile/8/0/000.p/64":
			b := append([]byte(nil), tile...)
			if tampered {
				b[0] ^= 1
			}
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	run := func(expected []byte) error {
		return verify(server.URL, vk, "example.com/pkg@v1.3.0", expected, signed(roots[31]), server.Client())
	}
	if err := run(records[3]); err != nil {
		t.Fatalf("valid run: %v", err)
	}
	tampered = true
	if err := run(records[3]); err == nil {
		t.Fatal("tampered tile accepted")
	} else {
		t.Logf("tampered tile rejected: %v", err)
	}
	tampered = false
	if err := run(records[4]); err == nil {
		t.Fatal("wrong record accepted")
	} else {
		t.Logf("wrong record rejected: %v", err)
	}
}

func TestIyiFixture(t *testing.T) {
	dir := os.Getenv("IYI_FIXTURE_DIR")
	if dir == "" {
		t.Skip("IYI_FIXTURE_DIR not set")
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	latest, lookup, tile := read("latest"), read("lookup"), read("tile")
	record, key, old := read("record"), string(read("key")), read("old")
	tampered := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Write(latest)
		case "/lookup/example.com/pkg3@v1.0.0":
			w.Write(lookup)
		case "/tile/8/0/000.p/64":
			b := append([]byte(nil), tile...)
			if tampered {
				b[0] ^= 1
			}
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	run := func(expected []byte) error {
		return verify(server.URL, key, "example.com/pkg3@v1.0.0", expected, old, server.Client())
	}
	if err := run(record); err != nil {
		t.Fatal(err)
	}
	tampered = true
	verifier, err := note.NewVerifier(key)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := checkpoint(latest, verifier)
	if err != nil {
		t.Fatal(err)
	}
	_, err = authenticatedHashes(tree, tileReader{server.URL, server.Client()}).ReadHashes([]int64{tlog.StoredHashIndex(0, 0)})
	if err == nil {
		t.Fatal("tampered tile authentication guard accepted corrupted data")
	}
	t.Logf("tampered tile authentication guard rejected: %v", err)
	if err := run(record); err == nil {
		t.Fatal("tampered iyi tile accepted")
	} else {
		t.Logf("tampered iyi tile rejected: %v", err)
	}
	tampered = false
	wrong := append([]byte(nil), record...)
	wrong[len(wrong)-2] ^= 1
	if err := run(wrong); err == nil {
		t.Fatal("wrong iyi record accepted")
	} else {
		t.Logf("wrong iyi record rejected: %v", err)
	}
}

func TestIyiTileGuard(t *testing.T) {
	dir := os.Getenv("IYI_FIXTURE_DIR")
	if dir == "" {
		t.Skip("IYI_FIXTURE_DIR not set")
	}
	load := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	verifier, err := note.NewVerifier(string(load("key")))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := checkpoint(load("latest"), verifier)
	if err != nil {
		t.Fatal(err)
	}
	tile := load("tile")
	tile[0] ^= 1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(tile) }))
	defer server.Close()
	_, err = authenticatedHashes(tree, tileReader{server.URL, server.Client()}).ReadHashes([]int64{tlog.StoredHashIndex(0, 0)})
	if err == nil {
		t.Fatal("tampered tile authentication guard accepted corrupted data")
	}
	t.Logf("tampered tile rejected: %v", err)
}
