// Command tenant-transfer operates on one explicit company. Archives use
// stdin/stdout so that operators can control encryption and storage separately.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/besart951/go_infra_link/backend/transfer"
	"github.com/jackc/pgx/v5/pgxpool"
)

func read(input io.Reader, v any) error {
	limited := &io.LimitedReader{R: input, N: 128 << 20}
	d := json.NewDecoder(limited)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return errors.New("invalid archive")
	}
	if d.Decode(&struct{}{}) != io.EOF || limited.N == 0 {
		return errors.New("invalid or oversized archive")
	}
	return nil
}
func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("tenant-transfer", flag.ContinueOnError)
	tenant := flags.String("tenant", "", "explicit destination company UUID")
	var source transfer.LegacyScope
	flags.StringVar(&source.Application, "source-application", "", "reviewed CLinks application ID")
	flags.StringVar(&source.Company, "source-company", "", "reviewed CLinks company ID")
	flags.StringVar(&source.ApplicationTenant, "source-application-tenant", "", "reviewed CLinks application tenant ID")
	base := flags.String("base", "", "reviewed frozen baseline digest for replacement")
	expected := flags.String("digest", "", "independently reviewed incoming digest")
	if len(args) == 0 {
		return errors.New("expected export, normalize-legacy, verify, import, freeze or thaw")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *tenant == "" || flags.NArg() != 0 {
		return errors.New("one company UUID is required")
	}
	op := args[0]
	if op == "normalize-legacy" {
		var legacy transfer.LegacyExport
		if err := read(in, &legacy); err != nil {
			return err
		}
		b, err := transfer.NormalizeLegacy(legacy, source, *tenant)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(b)
	}
	var b transfer.Bundle
	if op == "verify" || op == "import" {
		if err := read(in, &b); err != nil {
			return err
		}
		if err := b.Validate(*tenant); err != nil {
			return err
		}
		if op == "verify" {
			return json.NewEncoder(out).Encode(map[string]any{"digest": b.Digest, "counts": b.Counts()})
		}
		if *expected == "" || *expected != b.Digest {
			return transfer.ErrChanged
		}
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	switch op {
	case "export":
		b, err := transfer.Export(ctx, pool, *tenant)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(b)
	case "import":
		return transfer.Import(ctx, pool, *tenant, b, *base)
	case "freeze", "thaw":
		return transfer.Freeze(ctx, pool, *tenant, op == "freeze")
	default:
		return errors.New("unknown transfer operation")
	}
}
func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Company transfer failed. Check the company, mapping, scoped digest and database readiness.")
		os.Exit(1)
	}
}
