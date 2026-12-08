package router

import (
	"context"
	"errors"
	"testing"
	"time"
)

const devicePage = `function USERDevice(Domain,IpAddr,MacAddr){ this.x = "(";}
var UserDevinfo = new Array(new USERDevice("InternetGatewayDevice.LANDevice.1.X_HW_UserDev.1","192\x2e0\x2e2\x2e10","02\x3a00\x3a00\x3a00\x3a00\x3a01","SSID2","DHCP","","Online","WIFI","1\x3a56","kid\x2dphone","1","1","0","","0","85455"),new USERDevice("InternetGatewayDevice.LANDevice.1.X_HW_UserDev.2","","02\x3a00\x3a00\x3a00\x3a00\x3a02","SSID1","DHCP","","Offline","WIFI","","","1","0","0","","0","0"),null);`

func TestParseDevices(t *testing.T) {
	got := parseDevices(devicePage)
	if len(got) != 2 {
		t.Fatalf("want 2 devices, got %d", len(got))
	}
	d := got[0]
	if d.MAC != "02:00:00:00:00:01" || d.IP != "192.0.2.10" || d.Port != "SSID2" || !d.Online || d.HostName != "kid-phone" || d.Duration != "1:56" {
		t.Errorf("unexpected device %+v", d)
	}
	if got[1].Online {
		t.Errorf("second device should be offline")
	}
}

func TestParseStations(t *testing.T) {
	body := `function() { return new Array(new stAssociatedDevice("InternetGatewayDevice\x2eLANDevice\x2e1\x2eWLANConfiguration\x2e5\x2eAssociatedDevice\x2e1","02\x3aAA\x3a00\x3a00\x3a00\x3a03","3600","6","78","\x2d47","\x2d83","36","47","11ax","0","1","0","192\x2e0\x2e2\x2e20","tablet","1\x2a1","0","0","0","0","0"),null); }`
	got := parseStations(body)
	if len(got) != 1 {
		t.Fatalf("want 1 station, got %d", len(got))
	}
	s := got[0]
	if s.Slot != 5 || s.MAC != "02:aa:00:00:00:03" || s.RSSI != -47 || s.Uptime != 3600 || s.IP != "192.0.2.20" || s.Name != "tablet" {
		t.Errorf("unexpected station %+v", s)
	}
}

func TestParseSSIDsFromWlanBasic(t *testing.T) {
	body := `var WlanArr = new Array(new stWlan("InternetGatewayDevice\x2eLANDevice\x2e1\x2eWLANConfiguration\x2e1","ath0","1","Home"),new stWlan("InternetGatewayDevice\x2eLANDevice\x2e1\x2eWLANConfiguration\x2e2","ath1","0","Home\x2dkids"),null);`
	got := parseSSIDs(body)
	if len(got) != 2 || got[1].Slot != 2 || got[1].Enabled || got[1].Name != "Home-kids" || !got[0].Enabled {
		t.Errorf("unexpected ssids %+v", got)
	}
}

func TestParseTraffic(t *testing.T) {
	wan := `return new Array(new WaninfoStats("x.Stats","1","2","3","4","5","6","7","8","9","10","1","24","2","10","0","0"),null);`
	c, ok := parseWANCounter(wan)
	if !ok || c.Up != 1<<32+24 || c.Down != 2<<32+10 || c.Wrap32 {
		t.Errorf("unexpected wan counter %+v", c)
	}

	wl := `new stPacketInfo("InternetGatewayDevice\x2eLANDevice\x2e1\x2eWLANConfiguration\x2e2","100","1","200","2")`
	got := parseSSIDCounters(wl)
	if len(got) != 1 || got[0].Source != "ssid2" || got[0].Down != 100 || got[0].Up != 200 || !got[0].Wrap32 {
		t.Errorf("unexpected ssid counters %+v", got)
	}
}

func TestParseBlockList(t *testing.T) {
	body := `var enableFilter = '1';
var Mode = '0';
var MacFilterSrc = new Array(new stMacFilter("InternetGatewayDevice.X_HW_Security.WLANMacFilter.1","SSID-1","tv","02:00:00:00:00:09"),null);
<input type="hidden" name="onttoken" id="hwonttoken" value="abc123">`
	l := parseBlockList(body)
	if !l.Enabled || !l.Blacklist || len(l.Entries) != 1 || l.Entries[0].MAC != "02:00:00:00:00:09" {
		t.Errorf("unexpected block list %+v", l)
	}
	if firstGroup(pageToken, body) != "abc123" {
		t.Errorf("token not parsed")
	}
}

func TestGuardBlocksWritesInDryRun(t *testing.T) {
	fake := NewFake()
	q := NewQueue(fake, false, time.Minute)

	err := q.Do(context.Background(), func(d Driver) error {
		if _, err := d.ListSSIDs(context.Background()); err != nil {
			return err
		}
		return d.SetSSIDEnabled(context.Background(), 2, false)
	})

	if !errors.Is(err, ErrDryRun) {
		t.Fatalf("want ErrDryRun, got %v", err)
	}
	if len(fake.Writes) != 0 {
		t.Fatalf("dry-run reached the modem: %v", fake.Writes)
	}
	if fake.Logins != 1 || fake.Logouts != 1 {
		t.Fatalf("want one login and one logout, got %d/%d", fake.Logins, fake.Logouts)
	}
}

func TestQueueBacksOffWhenModemIsBusy(t *testing.T) {
	fake := NewFake()
	fake.LoginErr = ErrBusy
	q := NewQueue(fake, false, 2*time.Minute)

	if err := q.Do(context.Background(), func(Driver) error { return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}

	fake.Set(func(f *Fake) { f.LoginErr = nil })
	if err := q.Do(context.Background(), func(Driver) error { return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("want back-off ErrBusy, got %v", err)
	}
	if fake.Logins != 0 {
		t.Fatalf("queue retried login during back-off")
	}
}
