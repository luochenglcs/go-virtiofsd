# MemFS (Memory Filesystem) Usage Guide

This guide demonstrates how to use the `memfs` example from go-virtiofsd to provide an in-memory filesystem to a QEMU/KVM virtual machine via virtio-fs.

## Overview

MemFS is a fully in-memory filesystem that provides fast, temporary storage for guest VMs. Unlike the passthrough filesystem, all data is stored in the host's RAM and **is lost when the daemon stops**.

```
┌─────────────────────────────────────────────────────────────┐
│                        Host System                          │
│                                                             │
│  ┌─────────────┐     Unix Socket      ┌─────────────────┐  │
│  │   memfs     │◄────────────────────►│      QEMU       │  │
│  │  virtiofsd  │  /tmp/memfs.sock     │                 │  │
│  └──────┬──────┘                      │  ┌───────────┐  │  │
│         │                             │  │   Guest   │  │  │
│         ▼                             │  │    VM     │  │  │
│  ┌─────────────┐                      │  │           │  │  │
│  │   Host RAM  │                      │  │  /mnt ◄───┼──┼──┤ virtio-fs
│  │  (storage)  │                      │  │           │  │  │
│  └─────────────┘                      │  └───────────┘  │  │
│                                       └─────────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

## Features

- **Fast I/O**: All operations happen in RAM
- **Zero host filesystem footprint**: No disk writes
- **Full POSIX support**: Regular files, directories, symlinks, hard links
- **Extended attributes (xattr)**: Support for metadata
- **Atomic operations**: Thread-safe concurrent access

## Prerequisites

- Linux host with KVM support
- QEMU 4.2+ (with vhost-user-fs support)
- Go 1.21+
- A Linux guest image with virtiofs support (kernel 5.4+)

## Quick Start

### Step 1: Build the MemFS Example

```bash
cd /path/to/go-virtiofsd
go build -o memfs ./example/memfs
```

Or using make:

```bash
make build
# Binary will be at bin/memfs
```

### Step 2: Start the MemFS Daemon

```bash
./memfs -socket /tmp/vfsd.sock
```

**Parameters:**

| Flag | Default | Description |
|------|---------|-------------|
| `-socket` | `/tmp/virtiofsd-memfs.sock` | Path to the vhost-user socket |
| `-log-level` | `info` | Log verbosity level: `error`, `warn`, `info`, `debug`, `trace` |

You can also set the log level via the `VIRTIOFSD_LOG_LEVEL` environment variable.

**Examples:**

```bash
# Run with default info level
./memfs -socket /tmp/memfs.sock

# Run with debug logging for troubleshooting
./memfs -socket /tmp/memfs.sock -log-level debug

# Run with minimal error-only logging
./memfs -socket /tmp/memfs.sock -log-level error
```

You should see output like:

```
2026/05/06 15:00:00 Starting memfs (in-memory filesystem)
2026/05/06 15:00:00 virtiofsd: listening on /tmp/memfs.sock
```

### Step 3: Start QEMU with virtio-fs

```bash
qemu-system-x86_64 \
    -m 4G \
    -smp 2 \
    -cpu host \
    -enable-kvm \
    -object memory-backend-memfd,id=mem,size=4G,share=on \
    -numa node,memdev=mem \
    -chardev socket,id=vfsd,path=/tmp/vfsd.sock \
    -device vhost-user-fs-pci,chardev=vfsd,tag=myfs \
    -kernel /path/to/vmlinuz \
    -initrd /path/to/initrd.img \
    -append "console=ttyS0 rd.shell rd.break=pre-mount" \
    -nographic
```

### Step 4: Mount virtio-fs in the Guest

```bash
# Create mount point
mkdir -p /mnt/mem

# Mount virtio-fs
mount -t virtiofs memfs /mnt/mem

# Verify
df -h /mnt/mem
ls -la /mnt/mem
```

## Usage Examples

### Example 1: Basic File Operations

```bash
# Create files
echo "Hello, MemFS!" > /mnt/mem/hello.txt
cat /mnt/mem/hello.txt

# Create directories
mkdir -p /mnt/mem/data/logs

# Copy files
cp /etc/passwd /mnt/mem/data/

# List contents
ls -laR /mnt/mem/
```

### Example 2: Temporary Build Directory

Use MemFS as a fast temporary directory for builds:

```bash
# Mount memfs at /tmp for fast temp storage
mount -t virtiofs memfs /tmp

# Run builds - all temp files in RAM
cd /workspace
./configure
make -j$(nproc)
```

### Example 3: In-Memory Database

Run a database with data stored in RAM:

```bash
# Create database directory
mkdir -p /mnt/mem/postgres

# Start PostgreSQL with data in memfs
pg_ctl -D /mnt/mem/postgres initdb
pg_ctl -D /mnt/mem/postgres start

# Ultra-fast database operations (but volatile!)
```

### Example 4: RAM Disk for Caching

```bash
# Use as application cache
mkdir /mnt/mem/cache
export CACHE_DIR=/mnt/mem/cache

# Application uses fast in-memory cache
./myapp --cache-dir=$CACHE_DIR
```

### Example 5: Symlinks and Hard Links

```bash
# Create a file
echo "original content" > /mnt/mem/original.txt

# Create symbolic link
ln -s original.txt /mnt/mem/symlink.txt

# Create hard link
ln /mnt/mem/original.txt /mnt/mem/hardlink.txt

# Verify
ls -li /mnt/mem/*.txt
cat /mnt/mem/symlink.txt
cat /mnt/mem/hardlink.txt
```

### Example 6: Extended Attributes

```bash
# Set extended attribute
setfattr -n user.description -v "important file" /mnt/mem/hello.txt

# Get extended attribute
getfattr -n user.description /mnt/mem/hello.txt

# List all extended attributes
getfattr -d /mnt/mem/hello.txt
```

## Use Cases

### When to Use MemFS

| Use Case | Why MemFS |
|----------|-----------|
| Temporary files | Fast, auto-cleanup on restart |
| Build artifacts | Speed up compilation |
| Test environments | Quick setup/teardown |
| Caching layers | Ultra-low latency |
| CI/CD pipelines | Ephemeral storage |

### When NOT to Use MemFS

| Scenario | Why Not |
|----------|---------|
| Persistent data | Data lost on shutdown |
| Large datasets | Limited by host RAM |
| Production databases | No durability guarantees |
| Long-term storage | Volatile by design |

## Advanced Configuration

### Running with Systemd

Create `/etc/systemd/system/memfs.service`:

```ini
[Unit]
Description=MemFS Virtio-FS Daemon
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/memfs -socket /run/memfs/memfs.sock
RuntimeDirectory=memfs
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

### Combining with Passthrough

Use both memfs and passthrough for different purposes:

```bash
# Start memfs for temp storage
./memfs -socket /tmp/memfs.sock &

# Start passthrough for persistent data
./passthrough -socket /tmp/data.sock -source /data &
```

QEMU configuration:

```bash
qemu-system-x86_64 \
    ... \
    -chardev socket,id=mem,path=/tmp/memfs.sock \
    -device vhost-user-fs-pci,chardev=mem,tag=tmpfs \
    -chardev socket,id=data,path=/tmp/data.sock \
    -device vhost-user-fs-pci,chardev=data,tag=datafs \
    ...
```

Guest mounts:

```bash
mount -t virtiofs tmpfs /tmp      # Fast temp storage
mount -t virtiofs datafs /data    # Persistent storage
```

## Troubleshooting

### Out of Memory

If the host runs out of memory:

```bash
# Check memory usage
free -h

# Monitor memfs daemon
top -p $(pgrep memfs)
```

**Solution:** Limit file sizes in the guest or increase host RAM.

### Permission Denied

```
mount: permission denied
```

**Solution:** Check socket permissions:

```bash
ls -la /tmp/memfs.sock
chmod 666 /tmp/memfs.sock
```

### Data Persistence Question

**Q:** How do I persist data from MemFS?

**A:** MemFS is intentionally volatile. To persist data:

```bash
# Before shutdown, copy to persistent storage
cp -r /mnt/mem/important/* /mnt/persistent/

# Or use passthrough for persistent needs
```

## Implementation Details

### Memory Management

- Files are stored as byte slices in Go
- No memory limits enforced (uses host RAM)
- Garbage collected when files are deleted

### Thread Safety

- All operations are protected by read-write mutex
- Safe for concurrent access from multiple processes

### Supported Operations

| Operation | Supported |
|-----------|-----------|
| Create file | ✅ |
| Read/Write | ✅ |
| Delete | ✅ |
| Rename | ✅ |
| Mkdir/Rmdir | ✅ |
| Symlink | ✅ |
| Hard link | ✅ |
| Chmod/Chown | ✅ |
| Xattr | ✅ |
| Statfs | ✅ |

## Cleanup

### Stop the Daemon

```bash
# Foreground
Ctrl+C

# Background
pkill memfs

# Remove socket
rm -f /tmp/memfs.sock
```

### Guest Unmount

```bash
umount /mnt/mem
```

**Warning:** All data in MemFS will be lost when the daemon stops!

## References

- [QEMU virtio-fs documentation](https://qemu.readthedocs.io/en/latest/tools/virtiofsd.html)
- [virtio-fs specification](https://virtio-fs.gitlab.io/)
- [Linux virtiofs documentation](https://www.kernel.org/doc/html/latest/filesystems/virtiofs.html)
