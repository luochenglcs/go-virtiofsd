// Package virtiofsd provides a framework for building virtio-fs backends.
//
// It is analogous to go-fuse but targets the vhost-user virtio-fs transport
// instead of /dev/fuse. Users implement the filesystem.FileSystem interface
// (or embed filesystem.DefaultFileSystem) and call virtiofsd.Serve to start
// the vhost-user backend.
//
// Example:
//
//	fs := &MyFS{}
//	if err := virtiofsd.Serve("/tmp/vfsd.sock", fs, nil); err != nil {
//	    log.Fatal(err)
//	}
package virtiofsd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/logger"
	"github.com/virtiofsd/go-virtiofsd/server"
	"github.com/virtiofsd/go-virtiofsd/vhost"
)

// Options configures the virtio-fs backend.
type Options struct {
	// HandleSignals controls whether Serve installs SIGINT/SIGTERM handlers
	// for graceful shutdown. Default is true.
	HandleSignals bool

	// Tag is the virtio-fs tag used by the guest to identify this filesystem.
	// Must not exceed 36 bytes. If empty, a default tag will be used.
	Tag string

	// LogLevel sets the logging verbosity. Valid values: "error", "warn", "info", "debug", "trace".
	// Default is "info". Can also be set via VIRTIOFSD_LOG_LEVEL environment variable.
	LogLevel string
}

// DefaultOptions returns the default options.
func DefaultOptions() *Options {
	return &Options{HandleSignals: true, Tag: "virtiofs", LogLevel: "info"}
}

// Serve creates a vhost-user backend on socketPath, serving the given
// filesystem, and blocks until the backend exits. If opts is nil, default
// options are used.
func Serve(socketPath string, fs filesystem.FileSystem, opts *Options) error {
	if opts == nil {
		opts = DefaultOptions()
	}

	// Set log level if specified
	if opts.LogLevel != "" {
		if level, err := logger.ParseLevel(opts.LogLevel); err == nil {
			logger.SetLevel(level)
		}
	}

	srv := server.New(fs)
	backend, err := vhost.NewBackend(srv, socketPath, opts.Tag)
	if err != nil {
		return fmt.Errorf("virtiofsd: create backend: %w", err)
	}

	if opts.HandleSignals {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			logger.Infof("virtiofsd: shutting down")
			backend.Stop()
		}()
	}

	logger.Infof("virtiofsd: listening on %s", socketPath)
	return backend.Run()
}
