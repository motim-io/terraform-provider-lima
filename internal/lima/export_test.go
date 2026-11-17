package lima

import "github.com/motim/terraform-provider-lima/internal/helpers"

// export_test.go exports internal symbols for use by lima_test package.
// This file is in package lima (not lima_test) so it can access private symbols.

// ── Functions exported for testing ──────────────────────────────────────────

var (
	BuildCommandErrorFunc        = buildCommandError
	BuildFlagsFunc               = buildFlags
	BuildOverrideFlagsFunc       = buildOverrideFlags
	BuildSrcByNameFunc           = buildSrcByName
	ConfiguresAnythingFunc       = configuresAnything
	DeepCopyFunc                 = helpers.DeepCopy
	DocImagesFunc                = docImages
	FilterZeroValuesFunc         = helpers.FilterZeroValues
	HasCommandErrorReasonFunc    = hasCommandErrorReason
	HashDocumentFunc             = helpers.HashDocument
	HasImagesFunc                = hasImages
	IsZeroFunc                   = helpers.IsZero
	MergeDstOverSrcFunc          = mergeDstOverSrc
	MergeMapsFunc                = mergeMaps
	MergeSliceFunc               = mergeSlice
	NormalizeValueFunc           = normalizeValue
	ParseSizeToGiBFunc           = parseSizeToGiB
	ParseVersionOutputFunc       = parseVersionOutput
	RedactArgsFunc               = redactArgs
	RedactEnvValueFunc           = redactEnvValue
	SanitizeStderrLinesFunc      = sanitizeStderrLines
	SortedMapFunc                = helpers.SortedMap
	WrapFunc                     = helpers.Wrap
	TemplateExistsFunc           = templateExists
	UnquoteMessageFunc           = unquoteMessage
	DecodeFallbackFunc           = decodeFallback
	UnsupportedLimactlVersionErr = unsupportedLimactlVersionError
	ResolveSymlinkFunc           = resolveSymlink
	VerifyBinarySafeFunc         = verifyBinarySafe
	ValidateSocketPathFunc       = validateSocketPath
	IsDiskExistsFunc             = isDiskExists
	IsDiskInUseFunc              = isDiskInUse
	IsDiskShrinkFunc             = isDiskShrink
	IsInstanceProtectedFunc      = isInstanceProtected
	IsNetworkReservedFunc        = isNetworkReserved
	IsErrorReasonFunc            = isErrorReason
	PollLoopFunc                 = PollLoop
	ExponentialDelayFunc         = ExponentialDelay
	NewPollerFunc                = NewPoller
	NewKeyedLockFunc             = NewKeyedLock
	NewConfigRouterFunc          = NewConfigRouter
	NewServiceFunc               = NewService
	NewDefaultServiceFunc        = NewDefaultService
	NewControllerFunc            = NewController
	AwaitSharedSetupFunc         = AwaitSharedSetup
	LockKeyFunc                  = LockKey
	PollFunc                     = Poll
	VerifyTemplateFunc           = verifyTemplate
	TimeoutErrorFunc             = TimeoutError
	ParseHostInfoFunc            = parseHostInfo
)

// ── Types exported for testing ──────────────────────────────────────────────

type LogLine = logLine
type CommandError = commandError

var (
	LogLineType      = (*LogLine)(nil)
	CommandErrorType = (*CommandError)(nil)
	PollErrorType    = (*PollError)(nil)
)

// ── Constants exported for testing ──────────────────────────────────────────

const (
	DefaultSSHSockSuffix        = defaultSSHSockSuffix
	DefaultSSHSockRandomLen     = defaultSSHSockRandomLen
	DefaultTtyFalseFlag         = defaultTtyFalseFlag
	DefaultSubCommandCreate     = defaultSubCommandCreate
	DefaultSubCommandClone      = defaultSubCommandClone
	DefaultUnixPathMax          = defaultUnixPathMax
	DefaultYAMLIndent           = defaultYAMLIndent
	DefaultLimactlBinary        = defaultLimactlBinary
	LimactlWaitDelay            = limactlWaitDelay
	DefaultServiceTimeout       = defaultServiceTimeout
	DefaultStartInstanceTimeout = defaultStartInstanceTimeout
	DefaultPollTimeout          = defaultPollTimeout
	DefaultPollMaxRetries       = defaultPollMaxRetries
	DefaultPollInitialDelay     = defaultPollInitialDelay
	DefaultPollMaxDelay         = defaultPollMaxDelay
	DefaultMaxPollOptions       = defaultMaxPollOptions
	DefaultSharedSetupKey       = defaultSharedSetupKey
	StatusAbsent                = statusAbsent
	StatusPresent               = statusPresent
	SensitiveArgSplitN          = sensitiveArgSplitN
	MaxCommandErrorDetailsLines = maxCommandErrorDetailsLines
	MinLimactlVersion           = minLimactlVersion
	MaxTestedLimactlVersion     = maxTestedLimactlVersion
)

var DefaultLimaHome = defaultLimaHome
