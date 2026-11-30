// Command goverify independently verifies staging checksum database responses.
// The x/mod note and tlog packages are distributed under a BSD-style license.
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/sumdb/note"
	"golang.org/x/mod/sumdb/tlog"
)

func authenticatedHashes(tree tlog.Tree, tiles tileReader) tlog.HashReader {
	return tlog.TileHashReader(tree, tiles)
}

const origin = "sum-staging.iyi.dev"

type tileReader struct {
	base   string
	client *http.Client
}

func (r tileReader) Height() int                     { return 8 }
func (r tileReader) SaveTiles([]tlog.Tile, [][]byte) {}
func (r tileReader) ReadTiles(tiles []tlog.Tile) ([][]byte, error) {
	out := make([][]byte, 0, len(tiles))
	for _, tile := range tiles {
		b, err := get(r.client, r.base+"/"+tile.Path())
		if err != nil {
			return nil, err
		}
		if len(b) != tile.W*tlog.HashSize {
			return nil, fmt.Errorf("invalid tile length %s", tile.Path())
		}
		out = append(out, b)
	}
	return out, nil
}
func get(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20|1))
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<20 {
		return nil, errors.New("response exceeds limit")
	}
	return b, nil
}
func checkpoint(raw []byte, verifier note.Verifier) (tlog.Tree, error) {
	n, err := note.Open(raw, note.VerifierList(verifier))
	if err != nil {
		return tlog.Tree{}, err
	}
	lines := strings.Split(n.Text, "\n")
	if len(lines) != 4 || lines[0] != origin || lines[3] != "" {
		return tlog.Tree{}, errors.New("invalid checkpoint origin or structure")
	}
	size, err := strconv.ParseInt(lines[1], 10, 64)
	if err != nil || size < 0 || strconv.FormatInt(size, 10) != lines[1] {
		return tlog.Tree{}, errors.New("invalid checkpoint size")
	}
	hash, err := tlog.ParseHash(lines[2])
	if err != nil {
		return tlog.Tree{}, err
	}
	return tlog.Tree{N: size, Hash: hash}, nil
}
func verify(base, key, lookup string, expected []byte, previous []byte, client *http.Client) error {
	verifier, err := note.NewVerifier(strings.TrimSpace(key))
	if err != nil {
		return err
	}
	if verifier.Name() != origin {
		return errors.New("not a staging verifier key")
	}
	latest, err := get(client, base+"/latest")
	if err != nil {
		return err
	}
	tree, err := checkpoint(latest, verifier)
	if err != nil {
		return err
	}
	response, err := get(client, base+"/lookup/"+lookup)
	if err != nil {
		return err
	}
	id, record, rest, err := tlog.ParseRecord(response)
	if err != nil {
		return err
	}
	if !bytes.Equal(record, expected) {
		return errors.New("lookup record does not match expected content")
	}
	lookupTree, err := checkpoint(rest, verifier)
	if err != nil {
		return err
	}
	if lookupTree.N > tree.N || id < 0 || id >= lookupTree.N {
		return errors.New("lookup outside checkpoint")
	}
	reader := authenticatedHashes(tree, tileReader{base, client})
	proof, err := tlog.ProveRecord(tree.N, id, reader)
	if err != nil {
		return err
	}
	if err := tlog.CheckRecord(proof, tree.N, tree.Hash, id, tlog.RecordHash(record)); err != nil {
		return fmt.Errorf("record proof: %w", err)
	}
	if err := checkConsistency(tree, lookupTree, reader); err != nil {
		return fmt.Errorf("lookup checkpoint: %w", err)
	}
	if len(previous) != 0 {
		old, err := checkpoint(previous, verifier)
		if err != nil {
			return err
		}
		if err := checkConsistency(tree, old, reader); err != nil {
			return err
		}
	}
	return nil
}
func checkConsistency(tree, old tlog.Tree, reader tlog.HashReader) error {
	if old.N > tree.N {
		return errors.New("checkpoint rollback")
	}
	if old.N == 0 {
		if old.Hash != sha256.Sum256(nil) {
			return errors.New("invalid empty tree hash")
		}
		return nil
	}
	proof, err := tlog.ProveTree(tree.N, old.N, reader)
	if err != nil {
		return err
	}
	if err := tlog.CheckTree(proof, tree.N, tree.Hash, old.N, old.Hash); err != nil {
		return fmt.Errorf("consistency proof: %w", err)
	}
	return nil
}
func main() {
	base := flag.String("base", "", "staging sumdb base URL")
	key := flag.String("key", "", "trusted staging verifier key")
	lookup := flag.String("lookup", "", "escaped module@version")
	record := flag.String("record", "", "path to expected record bytes")
	old := flag.String("previous", "", "optional previous signed checkpoint file")
	flag.Parse()
	if *base == "" || *key == "" || *lookup == "" || *record == "" {
		fmt.Fprintln(os.Stderr, "base, key, lookup and record are required")
		os.Exit(2)
	}
	expected, err := os.ReadFile(*record)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var previous []byte
	if *old != "" {
		previous, err = os.ReadFile(*old)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err = verify(strings.TrimRight(*base, "/"), *key, *lookup, expected, previous, &http.Client{Timeout: 30 * time.Second}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("staging checkpoint, inclusion and consistency verified")
}
