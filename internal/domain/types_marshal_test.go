package domain_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

const (
	testFirmwareImageLocation = "/tmp/fw.fd.gz"
	testGuestPortValue        = 80
	testGuestRangeLow         = 4000
	testGuestRangeHigh        = 4999
	testHostIPValue           = "0.0.0.0"
	testProtoValue            = "tcp"
	testNetworkName           = "tf-lima-shared"
	testMACAddressValue       = "aa:bb:cc:dd:ee:ff"
	testMetricValue           = 5
	testSSHLocalPortValue     = 22
	testEmptyMapKeyCount      = 0
	testSingleItemCount       = 1
	testRangeElementCount     = 2
)

// yamlMap runs a shape's MarshalYAML and returns the resulting map.
func yamlMap(t *testing.T, fn func() (any, error)) map[string]any {
	t.Helper()

	out, err := fn()
	if err != nil {
		t.Fatalf("MarshalYAML error = %v", err)
	}

	result, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("MarshalYAML returned %T (%v), want map[string]any", out, out)
	}

	return result
}

func TestFirmwareShapeMarshalYAML(t *testing.T) {
	t.Parallel()

	legacy := true
	fw := domain.FirmwareShape{
		LegacyBIOS: &legacy,
		Images:     []domain.FirmwareImage{{Location: testFirmwareImageLocation, Arch: "", Digest: "", VMType: "qemu"}},
	}

	got := yamlMap(t, fw.MarshalYAML)

	if got["legacyBIOS"] != true {
		t.Errorf("legacyBIOS = %v, want true", got["legacyBIOS"])
	}

	images, ok := got["images"].([]domain.FirmwareImage)
	if !ok {
		t.Fatalf("images type = %T, want []domain.FirmwareImage", got["images"])
	}

	if len(images) != testSingleItemCount {
		t.Errorf("images = %v, want 1 entry", images)
	}
}

func TestFirmwareShapeMarshalYAMLMinimal(t *testing.T) {
	t.Parallel()

	fw := domain.FirmwareShape{
		LegacyBIOS: nil,
		Images:     nil,
	}
	got := yamlMap(t, fw.MarshalYAML)

	if len(got) != testEmptyMapKeyCount {
		t.Errorf("empty firmware = %v, want empty", got)
	}
}

func TestPortForwardShapeMarshalYAML(t *testing.T) {
	t.Parallel()

	guestPort := testGuestPortValue
	mustBeZero := true
	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: &mustBeZero,
		GuestIP:           "10.0.0.2",
		GuestPort:         &guestPort,
		GuestPortRange:    []int{testGuestRangeLow, testGuestRangeHigh},
		GuestSocket:       "",
		HostIP:            testHostIPValue,
		HostPort:          nil,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             testProtoValue,
		Reverse:           true,
		Ignore:            false,
		Static:            false,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if got["guestIPMustBeZero"] != true {
		t.Errorf("guestIPMustBeZero = %v, want true", got["guestIPMustBeZero"])
	}

	if got["guestIP"] != "10.0.0.2" {
		t.Errorf("guestIP = %v, want 10.0.0.2", got["guestIP"])
	}

	if got["guestPort"] != testGuestPortValue {
		t.Errorf("guestPort = %v, want 80", got["guestPort"])
	}

	guestRange, ok := got["guestPortRange"].([]int)
	if !ok {
		t.Fatalf("guestPortRange type = %T, want []int", got["guestPortRange"])
	}

	if len(guestRange) != testRangeElementCount {
		t.Errorf("guestPortRange = %v, want 2 elements", guestRange)
	}

	if got["hostIP"] != testHostIPValue {
		t.Errorf("hostIP = %v, want 0.0.0.0", got["hostIP"])
	}

	if got["proto"] != testProtoValue {
		t.Errorf("proto = %v, want tcp", got["proto"])
	}

	if got["reverse"] != true {
		t.Errorf("reverse = %v, want true", got["reverse"])
	}
}

func TestPortForwardShapeMarshalYAMLOmitsZeros(t *testing.T) {
	t.Parallel()

	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          nil,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}
	got := yamlMap(t, portForward.MarshalYAML)

	if len(got) != testEmptyMapKeyCount {
		t.Errorf("empty port forward = %v, want empty", got)
	}
}

func TestInstanceNetworkMarshalYAML(t *testing.T) {
	t.Parallel()

	vznat := true
	metricValue := testMetricValue
	metric := uint32(metricValue)
	net := domain.InstanceNetwork{
		Lima:       testNetworkName,
		Socket:     "",
		VZNAT:      &vznat,
		MACAddress: testMACAddressValue,
		Interface:  "",
		Metric:     &metric,
	}

	got := yamlMap(t, net.MarshalYAML)

	if got["lima"] != testNetworkName {
		t.Errorf("lima = %v, want tf-lima-shared", got["lima"])
	}

	if got["vzNAT"] != true {
		t.Errorf("vzNAT = %v, want true", got["vzNAT"])
	}

	if got["macAddress"] != testMACAddressValue {
		t.Errorf("macAddress = %v, want aa:bb:cc:dd:ee:ff", got["macAddress"])
	}

	if got["metric"] != uint32(testMetricValue) {
		t.Errorf("metric = %v, want 5", got["metric"])
	}
}

func TestInstanceNetworkMarshalYAMLOmitsZeros(t *testing.T) {
	t.Parallel()

	net := domain.InstanceNetwork{
		Lima:       "",
		Socket:     "",
		VZNAT:      nil,
		MACAddress: "",
		Interface:  "",
		Metric:     nil,
	}
	got := yamlMap(t, net.MarshalYAML)

	if len(got) != testEmptyMapKeyCount {
		t.Errorf("empty network = %v, want empty", got)
	}
}

func TestSSHShapeMarshalYAML(t *testing.T) {
	t.Parallel()

	load := true
	port := testSSHLocalPortValue
	ssh := domain.SSHShape{
		LocalPort:         &port,
		LoadDotSSHPubKeys: &load,
		ForwardAgent:      nil,
		ForwardX11:        nil,
		ForwardX11Trusted: nil,
		OverVsock:         nil,
	}

	got := yamlMap(t, ssh.MarshalYAML)

	if got["loadDotSSHPubKeys"] != true {
		t.Errorf("loadDotSSHPubKeys = %v, want true", got["loadDotSSHPubKeys"])
	}

	if got["localPort"] != testSSHLocalPortValue {
		t.Errorf("localPort = %v, want 22", got["localPort"])
	}
}

func TestSSHShapeMarshalYAMLOmitsZeros(t *testing.T) {
	t.Parallel()

	ssh := domain.SSHShape{
		LocalPort:         nil,
		LoadDotSSHPubKeys: nil,
		ForwardAgent:      nil,
		ForwardX11:        nil,
		ForwardX11Trusted: nil,
		OverVsock:         nil,
	}
	got := yamlMap(t, ssh.MarshalYAML)

	if len(got) != testEmptyMapKeyCount {
		t.Errorf("empty ssh = %v, want empty", got)
	}
}
