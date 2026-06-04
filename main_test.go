package main

import (
	"testing"

	"github.com/dbcli/mycli/internal/constants"
	"github.com/spf13/pflag"
)

func newTestFlagSet() *pflag.FlagSet {
	f := pflag.NewFlagSet("test", pflag.ContinueOnError)
	f.StringP("host", "h", "", "")
	f.IntP("port", "P", 0, "")
	f.StringP("user", "u", "", "")
	f.StringP("password", "p", "", "")
	f.StringP("database", "D", "", "")
	f.StringP("socket", "S", "", "")
	f.String("charset", "", "")
	return f
}

func TestParseMySQLURI(t *testing.T) {
	conn, err := parseMySQLURI("mysql://mp_mts_test:P1jSUO0WQbJXD2v_2Xjs@master.344842126c714631.mysql.cloud.test.shopee.io:6606/shopee_sts_sandbox_dev_db")
	if err != nil {
		t.Fatal(err)
	}

	if conn.user != "mp_mts_test" {
		t.Fatalf("user = %q", conn.user)
	}
	if conn.password != "P1jSUO0WQbJXD2v_2Xjs" {
		t.Fatalf("password = %q", conn.password)
	}
	if conn.host != "master.344842126c714631.mysql.cloud.test.shopee.io" {
		t.Fatalf("host = %q", conn.host)
	}
	if conn.port != 6606 {
		t.Fatalf("port = %d", conn.port)
	}
	if conn.database != "shopee_sts_sandbox_dev_db" {
		t.Fatalf("database = %q", conn.database)
	}
}

func TestParseMySQLURIUnescapesValues(t *testing.T) {
	conn, err := parseMySQLURI("mysql://user%40name:p%40ss%3Aword@localhost:3307/db%2Fname?charset=utf8&socket=%2Ftmp%2Fmysql.sock")
	if err != nil {
		t.Fatal(err)
	}

	if conn.user != "user@name" {
		t.Fatalf("user = %q", conn.user)
	}
	if conn.password != "p@ss:word" {
		t.Fatalf("password = %q", conn.password)
	}
	if conn.database != "db/name" {
		t.Fatalf("database = %q", conn.database)
	}
	if conn.charset != "utf8" {
		t.Fatalf("charset = %q", conn.charset)
	}
	if conn.socket != "/tmp/mysql.sock" {
		t.Fatalf("socket = %q", conn.socket)
	}
}

func TestResolveConnectionOptionsUsesURIWithDefaults(t *testing.T) {
	conn, err := resolveConnectionOptions(newTestFlagSet(), []string{"mysql://user:pass@localhost/test"})
	if err != nil {
		t.Fatal(err)
	}

	if conn.host != "localhost" {
		t.Fatalf("host = %q", conn.host)
	}
	if conn.port != constants.DefaultPort {
		t.Fatalf("port = %d", conn.port)
	}
	if conn.user != "user" {
		t.Fatalf("user = %q", conn.user)
	}
	if conn.password != "pass" {
		t.Fatalf("password = %q", conn.password)
	}
	if conn.database != "test" {
		t.Fatalf("database = %q", conn.database)
	}
	if conn.charset != constants.DefaultCharset {
		t.Fatalf("charset = %q", conn.charset)
	}
}

func TestResolveConnectionOptionsLetsFlagsOverrideURI(t *testing.T) {
	f := newTestFlagSet()
	if err := f.Set("host", "override-host"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("port", "4406"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("user", "override-user"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("database", "override_db"); err != nil {
		t.Fatal(err)
	}

	conn, err := resolveConnectionOptions(f, []string{"mysql://user:pass@localhost:3306/test"})
	if err != nil {
		t.Fatal(err)
	}

	if conn.host != "override-host" {
		t.Fatalf("host = %q", conn.host)
	}
	if conn.port != 4406 {
		t.Fatalf("port = %d", conn.port)
	}
	if conn.user != "override-user" {
		t.Fatalf("user = %q", conn.user)
	}
	if conn.password != "pass" {
		t.Fatalf("password = %q", conn.password)
	}
	if conn.database != "override_db" {
		t.Fatalf("database = %q", conn.database)
	}
}
