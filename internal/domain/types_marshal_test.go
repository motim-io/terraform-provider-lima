package domain_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

const (
	testFirmwareImageLocation = "/tmp/fw.fd.gz"
	testGuestPortValue        = 80
	testGuestRangeLow         = 4000
	testGuestRangeHigh        = 4999
	testHostIPValue           = "0.0.0.0"
	testGuestIPValue          = "10.0.0.2"
	testProtoValue            = "tcp"
	testNetworkName           = "tf-lima-shared"
	testNetworkSocketValue    = "/tmp/tf-lima-net.sock"
	testNetworkInterfaceValue = "en0"
	testMACAddressValue       = "aa:bb:cc:dd:ee:ff"
	testMetricValue           = 5
	testSSHLocalPortValue     = 22
	testHostPortValue         = 8022
	testHostRangeLow          = 9000
	testHostRangeHigh         = 9999
	testHostSocketValue       = "/tmp/tf-lima-host.sock"
	testGuestSocketValue      = "/tmp/tf-lima-guest.sock"
	testSSHAltLocalPortValue  = 2222
	testEmptyMapKeyCount      = 0
	testSingleItemCount       = 1
	testRangeElementCount     = 2
	testPortForwardHostCount  = 5
	testPortForwardFlagCount  = 3
	testPortForwardAllCount   = 13
	testSSHAllFieldCount      = 6
	testSSHFlagCount          = 5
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := testGuestPortValue
	mustBeZero := true
	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: &mustBeZero,
		GuestIP:           testGuestIPValue,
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

	if got["guestIP"] != testGuestIPValue {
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
	helpers.SkipTestUnit(t)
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

func TestPortForwardShapeMarshalYAMLHostFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostPort := testHostPortValue
	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            testHostIPValue,
		HostPort:          &hostPort,
		HostPortRange:     []int{testHostRangeLow, testHostRangeHigh},
		HostSocket:        testHostSocketValue,
		Proto:             testProtoValue,
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if got["hostIP"] != testHostIPValue {
		t.Errorf("hostIP = %v, want 0.0.0.0", got["hostIP"])
	}

	if got["hostPort"] != testHostPortValue {
		t.Errorf("hostPort = %v, want 8022", got["hostPort"])
	}

	hostRange, ok := got["hostPortRange"].([]int)
	if !ok {
		t.Fatalf("hostPortRange type = %T, want []int", got["hostPortRange"])
	}

	if len(hostRange) != testRangeElementCount {
		t.Errorf("hostPortRange = %v, want 2 elements", hostRange)
	}

	if got["hostSocket"] != testHostSocketValue {
		t.Errorf("hostSocket = %v, want %s", got["hostSocket"], testHostSocketValue)
	}

	if got["proto"] != testProtoValue {
		t.Errorf("proto = %v, want tcp", got["proto"])
	}

	if len(got) != testPortForwardHostCount {
		t.Errorf("host-only port forward = %v, want %d host keys", got, testPortForwardHostCount)
	}
}

func TestPortForwardShapeMarshalYAMLFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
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
		Reverse:           true,
		Ignore:            true,
		Static:            true,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if got["reverse"] != true {
		t.Errorf("reverse = %v, want true", got["reverse"])
	}

	if got["ignore"] != true {
		t.Errorf("ignore = %v, want true", got["ignore"])
	}

	if got["static"] != true {
		t.Errorf("static = %v, want true", got["static"])
	}

	if len(got) != testPortForwardFlagCount {
		t.Errorf("flags-only port forward = %v, want %d flag keys", got, testPortForwardFlagCount)
	}
}

func TestPortForwardShapeMarshalYAMLAllFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := testGuestPortValue
	hostPort := testHostPortValue
	mustBeZero := true
	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: &mustBeZero,
		GuestIP:           testGuestIPValue,
		GuestPort:         &guestPort,
		GuestPortRange:    []int{testGuestRangeLow, testGuestRangeHigh},
		GuestSocket:       testGuestSocketValue,
		HostIP:            testHostIPValue,
		HostPort:          &hostPort,
		HostPortRange:     []int{testHostRangeLow, testHostRangeHigh},
		HostSocket:        testHostSocketValue,
		Proto:             testProtoValue,
		Reverse:           true,
		Ignore:            true,
		Static:            true,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if got["guestSocket"] != testGuestSocketValue {
		t.Errorf("guestSocket = %v, want %s", got["guestSocket"], testGuestSocketValue)
	}

	if got["hostSocket"] != testHostSocketValue {
		t.Errorf("hostSocket = %v, want %s", got["hostSocket"], testHostSocketValue)
	}

	if got["ignore"] != true {
		t.Errorf("ignore = %v, want true", got["ignore"])
	}

	if got["static"] != true {
		t.Errorf("static = %v, want true", got["static"])
	}

	if len(got) != testPortForwardAllCount {
		t.Errorf("full port forward = %v, want %d keys", got, testPortForwardAllCount)
	}
}

func TestPortForwardShapeMarshalYAMLMinimal(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	hostPort := testHostPortValue
	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          &hostPort,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if len(got) != testSingleItemCount {
		t.Fatalf("minimal port forward = %v, want 1 key", got)
	}

	if got["hostPort"] != testHostPortValue {
		t.Errorf("hostPort = %v, want 8022", got["hostPort"])
	}
}

func TestPortForwardShapeMarshalYAMLEMptyRanges(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	portForward := domain.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    []int{},
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          nil,
		HostPortRange:     []int{},
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}

	got := yamlMap(t, portForward.MarshalYAML)

	if len(got) != testEmptyMapKeyCount {
		t.Errorf("empty-range port forward = %v, want empty", got)
	}
}

func TestInstanceNetworkMarshalYAML(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	vznat := true
	metricValue := testMetricValue
	metric := uint32(metricValue)
	net := domain.InstanceNetwork{
		Lima:       testNetworkName,
		Socket:     testNetworkSocketValue,
		VZNAT:      &vznat,
		MACAddress: testMACAddressValue,
		Interface:  testNetworkInterfaceValue,
		Metric:     &metric,
	}

	got := yamlMap(t, net.MarshalYAML)

	if got["lima"] != testNetworkName {
		t.Errorf("lima = %v, want tf-lima-shared", got["lima"])
	}

	if got["socket"] != testNetworkSocketValue {
		t.Errorf("socket = %v, want %q", got["socket"], testNetworkSocketValue)
	}

	if got["vzNAT"] != true {
		t.Errorf("vzNAT = %v, want true", got["vzNAT"])
	}

	if got["macAddress"] != testMACAddressValue {
		t.Errorf("macAddress = %v, want aa:bb:cc:dd:ee:ff", got["macAddress"])
	}

	if got["interface"] != testNetworkInterfaceValue {
		t.Errorf("interface = %v, want %q", got["interface"], testNetworkInterfaceValue)
	}

	if got["metric"] != uint32(testMetricValue) {
		t.Errorf("metric = %v, want 5", got["metric"])
	}
}

func TestInstanceNetworkMarshalYAMLOmitsZeros(t *testing.T) {
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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
	helpers.SkipTestUnit(t)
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

func TestSSHShapeMarshalYAMLAllFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	load := true
	agent := false
	x11 := true
	trusted := false
	vsock := true
	port := testSSHAltLocalPortValue
	ssh := domain.SSHShape{
		LocalPort:         &port,
		LoadDotSSHPubKeys: &load,
		ForwardAgent:      &agent,
		ForwardX11:        &x11,
		ForwardX11Trusted: &trusted,
		OverVsock:         &vsock,
	}

	got := yamlMap(t, ssh.MarshalYAML)

	if got["localPort"] != testSSHAltLocalPortValue {
		t.Errorf("localPort = %v, want 2222", got["localPort"])
	}

	if got["loadDotSSHPubKeys"] != true {
		t.Errorf("loadDotSSHPubKeys = %v, want true", got["loadDotSSHPubKeys"])
	}

	if got["forwardAgent"] != false {
		t.Errorf("forwardAgent = %v, want false", got["forwardAgent"])
	}

	if got["forwardX11"] != true {
		t.Errorf("forwardX11 = %v, want true", got["forwardX11"])
	}

	if got["forwardX11Trusted"] != false {
		t.Errorf("forwardX11Trusted = %v, want false", got["forwardX11Trusted"])
	}

	if got["overVsock"] != true {
		t.Errorf("overVsock = %v, want true", got["overVsock"])
	}

	if len(got) != testSSHAllFieldCount {
		t.Errorf("full ssh = %v, want %d keys", got, testSSHAllFieldCount)
	}
}

func TestSSHShapeMarshalYAMLMinimal(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	port := testSSHLocalPortValue
	ssh := domain.SSHShape{
		LocalPort:         &port,
		LoadDotSSHPubKeys: nil,
		ForwardAgent:      nil,
		ForwardX11:        nil,
		ForwardX11Trusted: nil,
		OverVsock:         nil,
	}

	got := yamlMap(t, ssh.MarshalYAML)

	if len(got) != testSingleItemCount {
		t.Fatalf("minimal ssh = %v, want 1 key", got)
	}

	if got["localPort"] != testSSHLocalPortValue {
		t.Errorf("localPort = %v, want 22", got["localPort"])
	}
}

func TestSSHShapeMarshalYAMLBoolFlags(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	load := false
	agent := false
	x11 := false
	trusted := false
	vsock := false
	ssh := domain.SSHShape{
		LocalPort:         nil,
		LoadDotSSHPubKeys: &load,
		ForwardAgent:      &agent,
		ForwardX11:        &x11,
		ForwardX11Trusted: &trusted,
		OverVsock:         &vsock,
	}

	got := yamlMap(t, ssh.MarshalYAML)

	if got["loadDotSSHPubKeys"] != false {
		t.Errorf("loadDotSSHPubKeys = %v, want false", got["loadDotSSHPubKeys"])
	}

	if got["forwardAgent"] != false {
		t.Errorf("forwardAgent = %v, want false", got["forwardAgent"])
	}

	if got["forwardX11"] != false {
		t.Errorf("forwardX11 = %v, want false", got["forwardX11"])
	}

	if got["forwardX11Trusted"] != false {
		t.Errorf("forwardX11Trusted = %v, want false", got["forwardX11Trusted"])
	}

	if got["overVsock"] != false {
		t.Errorf("overVsock = %v, want false", got["overVsock"])
	}

	if len(got) != testSSHFlagCount {
		t.Errorf("false-flag ssh = %v, want %d keys", got, testSSHFlagCount)
	}
}

func TestSSHShapeMarshalYAMLPartialNil(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	port := testSSHLocalPortValue
	vsock := true
	ssh := domain.SSHShape{
		LocalPort:         &port,
		LoadDotSSHPubKeys: nil,
		ForwardAgent:      nil,
		ForwardX11:        &vsock,
		ForwardX11Trusted: nil,
		OverVsock:         &vsock,
	}

	got := yamlMap(t, ssh.MarshalYAML)

	if got["localPort"] != testSSHLocalPortValue {
		t.Errorf("localPort = %v, want 22", got["localPort"])
	}

	if got["forwardX11"] != true {
		t.Errorf("forwardX11 = %v, want true", got["forwardX11"])
	}

	if got["overVsock"] != true {
		t.Errorf("overVsock = %v, want true", got["overVsock"])
	}

	if _, ok := got["loadDotSSHPubKeys"]; ok {
		t.Errorf("loadDotSSHPubKeys = %v, want omitted", got["loadDotSSHPubKeys"])
	}

	if _, ok := got["forwardAgent"]; ok {
		t.Errorf("forwardAgent = %v, want omitted", got["forwardAgent"])
	}

	if _, ok := got["forwardX11Trusted"]; ok {
		t.Errorf("forwardX11Trusted = %v, want omitted", got["forwardX11Trusted"])
	}
}
