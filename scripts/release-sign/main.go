// Command release-sign makes and checks the signature the updater requires.
//
//	release-sign keygen FILE     write a new private key to FILE, print its public key
//	release-sign sign SUMS       sign SUMS with $USAGEBAT_SIGNING_KEY into SUMS.sig
//	release-sign verify SUMS     check SUMS.sig against the key built into the app
//
// The private key is the base64 of an Ed25519 seed. It never appears in the
// output of any of these commands.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/yutat23/usagebat/internal/selfupdate"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release-sign:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: release-sign keygen FILE | sign SUMS | verify SUMS")
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1])
	case "sign":
		return sign(args[1])
	case "verify":
		return verify(args[1])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func keygen(path string) error {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	// O_EXCL: a key that already exists is in use, and overwriting it would
	// leave every installed copy unable to update.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(private.Seed()) + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(public))
	return nil
}

func sign(sumsPath string) error {
	encoded := strings.TrimSpace(os.Getenv("USAGEBAT_SIGNING_KEY"))
	if encoded == "" {
		return errors.New("USAGEBAT_SIGNING_KEY is not set; releases must be signed")
	}
	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("USAGEBAT_SIGNING_KEY is not the base64 of an Ed25519 seed")
	}
	key := ed25519.NewKeyFromSeed(seed)
	public := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	if public != selfupdate.PublicKey {
		return errors.New("USAGEBAT_SIGNING_KEY does not belong to the public key built into the app")
	}
	sums, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	if err := os.WriteFile(sumsPath+".sig", selfupdate.Sign(sums, key), 0o644); err != nil {
		return err
	}
	return verify(sumsPath)
}

func verify(sumsPath string) error {
	sums, err := os.ReadFile(sumsPath)
	if err != nil {
		return err
	}
	signature, err := os.ReadFile(sumsPath + ".sig")
	if err != nil {
		return err
	}
	if err := selfupdate.Verify(sums, signature, selfupdate.PublicKey); err != nil {
		return err
	}
	if bytes.Count(sums, []byte("\n")) == 0 {
		return errors.New("the checksum list is empty")
	}
	fmt.Println("signature OK:", sumsPath)
	return nil
}
