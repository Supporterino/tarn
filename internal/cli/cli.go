package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// ErrHandled is returned by [Parse] when help or the version was printed; the caller exits 0.
var ErrHandled = errors.New("help or version shown")

const (
	envPrefixTarn = "TARN_"
	envPrefixDCSI = "DEMOCRATIC_CSI_"

	// envLogFormat is env-only: it has no flag and no DEMOCRATIC_CSI_ alias.
	envLogFormat = "TARN_LOG_FORMAT"
	// envLockBackend is env-only like envLogFormat (ADR 0016).
	envLockBackend = "TARN_LOCK_BACKEND"
	// envCSIVersion overrides the csi-version flag, as upstream's process.env.CSI_VERSION.
	envCSIVersion = "CSI_VERSION"
	// envSandbox prefixes the driver config path on Windows HostProcess containers.
	envSandbox = "CONTAINER_SANDBOX_MOUNT_POINT"

	flagDriverConfigFile = "driver-config-file"
	flagLogLevel         = "log-level"
	flagCSIVersion       = "csi-version"
	flagCSIName          = "csi-name"
	flagCSIMode          = "csi-mode"
	flagServerAddress    = "server-address"
	flagServerPort       = "server-port"
	flagServerSocket     = "server-socket"
	flagSocketMode       = "server-socket-permissions-mode"
	flagVersion          = "version"
)

// Options is the validated command line of the driver process.
type Options struct {
	DriverConfigFile            string // sandbox prefix applied
	LogLevel                    string // upstream level name
	LogFormat                   string // "json" or "text"
	LockBackend                 string // "", "auto", "memory" or "kubernetes"; TARN_LOCK_BACKEND only
	CSIVersion                  string // effective version (CSI_VERSION wins)
	CSISemver                   *semver.Version
	CSIName                     string
	CSIModes                    []string // "controller" and/or "node"
	ServerAddress               string
	ServerPort                  int
	ServerSocket                string
	ServerSocketPermissionsMode string
}

func logLevels() []string { return []string{"error", "warn", "info", "verbose", "debug", "silly"} }

func csiModes() []string { return []string{"controller", "node"} }

func logFormats() []string { return []string{"json", "text"} }

func lockBackends() []string { return []string{"auto", "memory", "kubernetes"} }

// csiVersions lists the accepted csi-version values: upstream's 0.2.0 … 1.11.0 plus 1.12.0 … 1.14.0.
func csiVersions() []string {
	v := []string{"0.2.0", "0.3.0"}
	for minor := 0; minor <= 14; minor++ {
		v = append(v, "1."+strconv.Itoa(minor)+".0")
	}
	return v
}

// Parse turns args into validated [Options]. Flags win over TARN_* variables, which win over
// DEMOCRATIC_CSI_* variables; all variables come from lookupEnv, never from the process. Help and
// version text goes to stdout and yields [ErrHandled].
//
// Ported from bin/democratic-csi (yargs setup and the checks after it).
func Parse(argv0 string, args []string, lookupEnv func(string) (string, bool), stdout io.Writer) (*Options, error) {
	// cobra falls back to os.Args[1:] for a nil slice.
	args = expandCSIMode(append([]string{}, args...))

	var opts *Options
	cmd := &cobra.Command{
		Use:                "tarn [options]",
		Short:              "Tarn CSI driver (democratic-csi compatible)",
		Args:               cobra.ArbitraryArgs,
		SilenceErrors:      true,
		SilenceUsage:       true,
		FParseErrWhitelist: cobra.FParseErrWhitelist{UnknownFlags: true},
		CompletionOptions:  cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if show, _ := cmd.Flags().GetBool(flagVersion); show {
				_, err := fmt.Fprintln(stdout, versionLine(argv0))
				if err != nil {
					return fmt.Errorf("write version: %w", err)
				}
				return ErrHandled
			}
			var err error
			opts, err = build(cmd.Flags(), lookupEnv)
			return err
		},
	}
	cmd.SetOut(stdout)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)

	f := cmd.Flags()
	f.String(flagDriverConfigFile, "", "provide a path to driver config file")
	f.String(flagLogLevel, "info", "log level ("+strings.Join(logLevels(), ", ")+")")
	f.String(flagCSIVersion, "", "version of the csi spec to advertise (0.2.0 … 1.14.0)")
	f.String(flagCSIName, "", "name to use for driver registration")
	f.StringArray(flagCSIMode, csiModes(), "mode of the controller ("+strings.Join(csiModes(), ", ")+")")
	f.String(flagServerAddress, "", "listen address for the server")
	f.Int(flagServerPort, 0, "listen port for the server")
	f.String(flagServerSocket, "", "listen socket for the server")
	f.String(flagSocketMode, "0600", "permissions on the socket file for the server")
	f.BoolP(flagVersion, "v", false, "show version number")

	if err := cmd.Execute(); err != nil {
		return nil, err
	}
	if opts == nil { // cobra printed help and skipped RunE
		return nil, ErrHandled
	}
	return opts, nil
}

// envValue returns the TARN_ then DEMOCRATIC_CSI_ variable for a flag; empty counts as unset.
func envValue(lookupEnv func(string) (string, bool), flag string) (string, bool) {
	name := strings.ToUpper(strings.ReplaceAll(flag, "-", "_"))
	for _, prefix := range []string{envPrefixTarn, envPrefixDCSI} {
		if v, ok := lookupEnv(prefix + name); ok && v != "" {
			return v, true
		}
	}
	return "", false
}

// bindEnv sets every flag the command line left alone from its environment variables.
func bindEnv(f *pflag.FlagSet, lookupEnv func(string) (string, bool)) error {
	var err error
	f.VisitAll(func(fl *pflag.Flag) {
		if err != nil || fl.Changed || fl.Name == flagVersion || fl.Name == "help" {
			return
		}
		v, ok := envValue(lookupEnv, fl.Name)
		if !ok {
			return
		}
		values := []string{v}
		if fl.Name == flagCSIMode {
			values = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
		}
		for _, s := range values {
			if e := f.Set(fl.Name, s); e != nil {
				err = fmt.Errorf("invalid value %q for %s: %w", s, fl.Name, e)
				return
			}
		}
	})
	return err
}

func checkChoice(name, value string, choices []string) error {
	if slices.Contains(choices, value) {
		return nil
	}
	return fmt.Errorf("invalid value %q for %s (choices: %s)", value, name, strings.Join(choices, ", "))
}

// build binds the environment, validates and fills [Options].
func build(f *pflag.FlagSet, lookupEnv func(string) (string, bool)) (*Options, error) {
	if err := bindEnv(f, lookupEnv); err != nil {
		return nil, err
	}
	// Flag lookups cannot fail: Parse defines every flag read here with the matching type.
	str := func(name string) string { v, _ := f.GetString(name); return v }
	port, _ := f.GetInt(flagServerPort)
	rawModes, _ := f.GetStringArray(flagCSIMode)

	o := &Options{
		DriverConfigFile:            str(flagDriverConfigFile),
		LogLevel:                    str(flagLogLevel),
		LogFormat:                   "json",
		CSIVersion:                  str(flagCSIVersion),
		CSIName:                     str(flagCSIName),
		ServerAddress:               str(flagServerAddress),
		ServerPort:                  port,
		ServerSocket:                str(flagServerSocket),
		ServerSocketPermissionsMode: str(flagSocketMode),
	}

	for _, r := range []struct{ name, value string }{
		{flagDriverConfigFile, o.DriverConfigFile},
		{flagCSIVersion, o.CSIVersion},
		{flagCSIName, o.CSIName},
	} {
		if r.value == "" {
			return nil, fmt.Errorf("%s is required", r.name)
		}
	}

	if err := checkChoice(flagLogLevel, o.LogLevel, logLevels()); err != nil {
		return nil, err
	}
	for _, m := range rawModes {
		if err := checkChoice(flagCSIMode, m, csiModes()); err != nil {
			return nil, err
		}
		if !slices.Contains(o.CSIModes, m) {
			o.CSIModes = append(o.CSIModes, m)
		}
	}
	if v, _ := lookupEnv(envLogFormat); v != "" {
		if err := checkChoice(envLogFormat, v, logFormats()); err != nil {
			return nil, err
		}
		o.LogFormat = v
	}
	if v, _ := lookupEnv(envLockBackend); v != "" {
		if err := checkChoice(envLockBackend, v, lockBackends()); err != nil {
			return nil, err
		}
		o.LockBackend = v
	}

	if v, _ := lookupEnv(envCSIVersion); v != "" {
		o.CSIVersion = v
	}
	if err := checkChoice(flagCSIVersion, o.CSIVersion, csiVersions()); err != nil {
		return nil, err
	}
	sv, err := semver.StrictNewVersion(o.CSIVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid value %q for %s: %w", o.CSIVersion, flagCSIVersion, err)
	}
	o.CSISemver = sv

	if o.ServerSocket == "" && o.ServerAddress == "" && o.ServerPort == 0 {
		return nil, errors.New("must listen on tcp and/or unix socket")
	}

	if mount, _ := lookupEnv(envSandbox); mount != "" {
		o.DriverConfigFile = mount + stripWindowsDriveLetter(o.DriverConfigFile)
	}
	return o, nil
}

// stripWindowsDriveLetter removes a leading "X:", as src/utils/general.js does.
func stripWindowsDriveLetter(p string) string {
	if len(p) >= 2 && p[1] == ':' && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') {
		return p[2:]
	}
	return p
}

// BindAddress returns "address:port" when both are set, else "".
func (o *Options) BindAddress() string {
	if o.ServerAddress == "" || o.ServerPort == 0 {
		return ""
	}
	// Not net.JoinHostPort: upstream does not bracket IPv6 addresses.
	return o.ServerAddress + ":" + strconv.Itoa(o.ServerPort)
}

// BindSocket returns the server socket as a unix:// URI, or "" when none is set.
func (o *Options) BindSocket() string {
	if o.ServerSocket == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(o.ServerSocket), "unix://") {
		return o.ServerSocket
	}
	return "unix://" + o.ServerSocket
}
