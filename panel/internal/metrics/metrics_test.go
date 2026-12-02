package metrics

import "testing"

const sampleBody = `# HELP telego_proxy_connections Current proxy connections
# TYPE telego_proxy_connections gauge
telego_proxy_connections{user="alice"} 3
telego_proxy_connections{user="bob"} 1
telego_proxy_connections 4
# HELP telego_proxy_traffic_bytes_sent Total bytes sent to clients
# TYPE telego_proxy_traffic_bytes_sent counter
telego_proxy_traffic_bytes_sent{user="alice"} 1048576
telego_proxy_traffic_bytes_sent{user="bob"} 2048
telego_proxy_traffic_bytes_sent 1050624
# HELP telego_proxy_traffic_bytes_received Total bytes received from clients
# TYPE telego_proxy_traffic_bytes_received counter
telego_proxy_traffic_bytes_received{user="alice"} 262144
telego_proxy_traffic_bytes_received 262144
# HELP telego_proxy_blocked_ips Blocked source IPs per user
# TYPE telego_proxy_blocked_ips counter
telego_proxy_blocked_ips{user="alice"} 2
`

func TestParseSample(t *testing.T) {
	snap, err := parse(sampleBody)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if snap.Totals.Connections != 4 {
		t.Fatalf("totals connections = %v, want 4 (sum of labelled + global)", snap.Totals.Connections)
	}
	alice := snap.PerUser["alice"]
	if alice.Connections != 3 || alice.TxBytes != 1048576 || alice.RxBytes != 262144 || alice.BlockedIPs != 2 {
		t.Fatalf("alice stats wrong: %+v", alice)
	}
	bob := snap.PerUser["bob"]
	if bob.Connections != 1 || bob.TxBytes != 2048 {
		t.Fatalf("bob stats wrong: %+v", bob)
	}
	if _, ok := snap.PerUser["carol"]; ok {
		t.Fatal("carol should not exist")
	}
}

func TestParseEmptyAndGarbage(t *testing.T) {
	snap, err := parse("")
	if err != nil || snap == nil {
		t.Fatalf("empty body should parse to empty snapshot: %v", err)
	}
	if _, err := parse("\n\nnot a metric\nfoo{unclosed 42\n"); err != nil {
		t.Fatalf("garbage lines should be skipped, not error: %v", err)
	}
}

func TestParseLabelWithComma(t *testing.T) {
	snap, err := parse(`telego_proxy_connections{user="a,b",dc="2"} 7` + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if u := snap.PerUser["a,b"]; u.Connections != 7 {
		t.Fatalf("label with comma misparsed: %+v", snap.PerUser)
	}
}
