package lima

import (
	"context"
	"io"
	"os/exec"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// export_test.go exports internal symbols for use by lima_test package.
// This file is in package lima (not lima_test) so it can access private symbols.

// ── Functions exported for testing ───────────────────────────────────────────

func ApplyCreateControlsFunc(ctx context.Context, s *Service, name string, cfg *InstanceConfig) error {
	return s.applyCreateControls(ctx, name, cfg)
}

func BuildCommandErrorFunc(ctx context.Context, binary string, args []string,
	stdout, stderr string, runErr error,
) error {
	return buildCommandError(ctx, binary, args, stdout, stderr, runErr)
}

func BuildOverrideFlagsFunc(cfg InstanceConfig) []string {
	return buildOverrideFlags(cfg)
}

func SetListExpressionFunc(field string, entries any) (string, error) {
	return setListExpression(field, entries)
}

func BuildSrcByNameFunc(src []any) (map[string]any, []string) {
	return buildSrcByName(src)
}

func ConfiguresAnythingFunc(doc map[string]any) bool {
	return configuresAnything(doc)
}

func DeepCopyFunc(input any) any {
	return helpers.DeepCopy(input)
}

func DefaultLimaHomeFunc() string {
	return defaultLimaHome()
}

func DocImagesFunc(doc map[string]any) []any {
	return docImages(doc)
}

func FilterZeroValuesFunc(m map[string]any) map[string]any {
	return helpers.FilterZeroValues(m)
}

func HasCommandErrorReasonFunc(err error, reason string) bool {
	return hasCommandErrorReason(err, reason)
}

func HasImagesFunc(doc map[string]any) bool {
	return hasImages(doc)
}

func MergeDstOverSrcFunc(dst []any, srcByName map[string]any, matched map[string]bool) []any {
	return mergeDstOverSrc(dst, srcByName, matched)
}

func MergeMapsFunc(dst, src map[string]any) map[string]any {
	return mergeMaps(dst, src)
}

func MergeSliceFunc(dst, src []any) []any {
	return mergeSlice(dst, src)
}

func NormalizeValueFunc(value any) any {
	return normalizeValue(value)
}

func ParseSizeToGiBFunc(size string) string {
	return parseSizeToGiB(size)
}

func ParseVersionOutputFunc(factory abi.VersionFactory, out string) (abi.GoVersion, error) {
	return parseVersionOutput(factory, out)
}

func MustParseVersionFunc(factory abi.VersionFactory, version string) abi.GoVersion {
	return mustParseVersion(factory, version)
}

func MustNewConfigRouterFunc(opts ConfigRouterOptions) *ConfigRouter {
	return mustNewConfigRouter(opts)
}

func RedactArgsFunc(args []string) []string {
	return redactArgs(args)
}

func RedactEnvValueFunc(key string) bool {
	return redactEnvValue(key)
}

func SanitizeStderrLinesFunc(stderr string) []logLine {
	return sanitizeStderrLines(stderr)
}

func SortedMapFunc(entries map[string]string) []string {
	return helpers.SortedMap(entries)
}

func UnquoteMessageFunc(raw string) string {
	return unquoteMessage(raw)
}

func DecodeFallbackFunc(input string) string {
	return decodeFallback(input)
}

func ResolveSymlinkFunc(path string) (string, error) {
	return resolveSymlink(path)
}

func ResolveBinaryTargetFunc(path, name string) (string, string, error) {
	return resolveBinaryTarget(path, name)
}

func ExecValidatedBinaryFunc(ctx context.Context, binary, argv0 string, args []string) *exec.Cmd {
	return execValidatedBinary(ctx, binary, argv0, args)
}

func ShimDispatchWarningFunc(path, target, invoked string) string {
	return shimDispatchWarning(path, target, invoked)
}

func VerifyBinarySafeFunc(path string) (string, error) {
	return verifyBinarySafe(path)
}

func ValidateSocketPathFunc(name, home string) error {
	return validateSocketPath(name, home)
}

func IsDiskExistsFunc(err error) bool {
	return isDiskExists(err)
}

func IsDiskShrinkFunc(err error) bool {
	return isDiskShrink(err)
}

func IsDiskInUseFunc(err error) bool {
	return isDiskInUse(err)
}

func IsInstanceProtectedFunc(err error) bool {
	return isInstanceProtected(err)
}

func IsInstanceExistsFunc(err error) bool {
	return isInstanceExists(err)
}

func IsNetworkExistsFunc(err error) bool {
	return isNetworkExists(err)
}

func LockHomeInstanceFunc(km *KeyedLock, home, instance string) {
	km.lockHomeInstance(home, instance)
}

func UnlockHomeInstanceFunc(km *KeyedLock, home, instance string) {
	km.unlockHomeInstance(home, instance)
}

func LockKeyFunc(home, name string) string {
	return lockKey(home, name)
}

func PollLoopFunc(ctx context.Context, check func(ctx context.Context) (bool, string, error),
	opts PollerOptions,
) (string, error) {
	return PollLoop(ctx, check, opts)
}

func ExponentialDelayFunc(delay, initial, ceiling time.Duration) time.Duration {
	return ExponentialDelay(delay, initial, ceiling)
}

func VerifyTemplateFunc(ctx context.Context, client TemplateClient, ref string, inst Instance) (TemplateMatch, error) {
	return verifyTemplate(ctx, client, ref, inst)
}

func TimeoutErrorFunc(timeout time.Duration, state string, start time.Time) *PollError {
	return TimeoutError(timeout, state, start)
}

func ParseHostInfoFunc(r io.Reader) (HostInfo, error) {
	return parseHostInfo(r)
}

func SSHQuote(s string) string {
	return sshQuote(s)
}

func SSHTransportTarget(transport *SSHTransport) string {
	return transport.target
}

func SSHTransportSSHPath(transport *SSHTransport) string {
	return transport.sshPath
}

func SSHTransportWaitDelay(transport *SSHTransport) time.Duration {
	return transport.waitDelay
}

func RemoteLimactlProbesFunc() []string {
	return remoteLimactlProbes()
}

func ValidateLimactlVersionFunc(installed abi.GoVersion, minVersion, maxVersion interfaces.Version) (string, error) {
	return validateLimactlVersion(installed, minVersion, maxVersion)
}

// ── Types exported for testing ──────────────────────────────────────────────

type LogLine = logLine
type CommandError = commandError

func UnsupportedLimactlVersionErr(installed, minimum string) error {
	return unsupportedLimactlVersionError(installed, minimum)
}

// ── Constants exported for testing ──────────────────────────────────────────

const (
	DefaultSSHSockSuffix        = helpers.SSHSockSuffix
	DefaultSSHSockRandomLen     = helpers.SSHSockRandomLen
	DefaultTtyFalseFlag         = defaultTtyFalseFlag
	DefaultSubCommandCreate     = defaultSubCommandCreate
	DefaultSubCommandClone      = defaultSubCommandClone
	DefaultUnixPathMax          = helpers.UnixPathMax
	DefaultYAMLIndent           = defaultYAMLIndent
	DefaultLimactlBinary        = defaultLimactlBinary
	DefaultSSHBinary            = defaultSSHBinary
	LimactlWaitDelay            = limactlWaitDelay
	DefaultServiceTimeout       = defaultServiceTimeout
	DefaultStartInstanceTimeout = defaultStartInstanceTimeout
	DefaultPollTimeout          = defaultPollTimeout
	DefaultPollMaxRetries       = defaultPollMaxRetries
	DefaultPollInitialDelay     = defaultPollInitialDelay
	DefaultPollMaxDelay         = defaultPollMaxDelay
	DefaultSharedSetupKey       = defaultSharedSetupKey
	StatusAbsent                = statusAbsent
	StatusPresent               = statusPresent
	SensitiveArgSplitN          = sensitiveArgSplitN
	MinLimactlVersion           = minLimactlVersion
	MaxTestedLimactlVersion     = maxTestedLimactlVersion
)
