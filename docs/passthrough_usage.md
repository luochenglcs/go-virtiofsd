# Passthrough Filesystem Usage Guide

This guide demonstrates how to use the `passthrough` example from go-virtiofsd to share a host directory with a QEMU/KVM virtual machine via virtio-fs.

## Overview

The passthrough filesystem exposes a local directory tree to the guest VM. All filesystem operations from the guest are forwarded to the underlying host filesystem.

```
┌─────────────────────────────────────────────────────────────┐
│                        Host System                          │
│                                                             │
│  ┌─────────────┐     Unix Socket      ┌─────────────────┐  │
│  │ passthrough │◄────────────────────►│      QEMU       │  │
│  │  virtiofsd  │  /tmp/vfsd.sock      │                 │  │
│  └──────┬──────┘                      │  ┌───────────┐  │  │
│         │                             │  │   Guest   │  │  │
│         ▼                             │  │    VM     │  │  │
│  ┌─────────────┐                      │  │           │  │  │
│  │ /tmp/shared │                      │  │  /mnt ◄───┼──┼──┤ virtio-fs
│  │  (source)   │                      │  │           │  │  │
│  └─────────────┘                      │  └───────────┘  │  │
│                                       └─────────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

## Prerequisites

- Linux host with KVM support
- QEMU 4.2+ (with vhost-user-fs support)
- Go 1.21+
- A Linux guest image with virtiofs support (kernel 5.4+)

## Quick Start

### Step 1: Build the Passthrough Example

```bash
cd /path/to/go-virtiofsd
go build -o passthrough ./example/passthrough
```

Or using make:

```bash
make build
```

### Step 2: Create a Shared Directory

```bash
mkdir -p /tmp/shared
echo "Hello from host!" > /tmp/shared/hello.txt
```

### Step 3: Start the Passthrough Daemon

```bash
./passthrough -socket /tmp/vfsd.sock -source /tmp/shared
```

**Parameters:**

| Flag | Default | Description |
|------|---------|-------------|
| `-socket` | `/tmp/virtiofsd-pt.sock` | Path to the vhost-user socket |
| `-source` | `/tmp/shared` | Host directory to share with the guest |
| `-log-level` | `info` | Log verbosity level: `error`, `warn`, `info`, `debug`, `trace` |

You can also set the log level via the `VIRTIOFSD_LOG_LEVEL` environment variable.

**Examples:**

```bash
# Run with default info level
./passthrough -socket /tmp/vfsd.sock -source /tmp/shared

# Run with debug logging for troubleshooting
./passthrough -socket /tmp/vfsd.sock -source /tmp/shared -log-level debug

# Run with minimal error-only logging
./passthrough -socket /tmp/vfsd.sock -source /tmp/shared -log-level error

# Use environment variable
VIRTIOFSD_LOG_LEVEL=trace ./passthrough -socket /tmp/vfsd.sock -source /tmp/shared
```

You should see output like:

```
2026/05/06 11:00:00 Starting passthrough example (sharing /tmp/shared)
2026/05/06 11:00:00 virtiofsd: listening on /tmp/vfsd.sock
```

### Step 4: Start QEMU with virtio-fs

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

**Key QEMU Options Explained:**

| Option | Purpose |
|--------|---------|
| `-object memory-backend-memfd,share=on` | Required for vhost-user shared memory |
| `-numa node,memdev=mem` | Associates memory with NUMA node |
| `-chardev socket,path=...` | Connects to the virtiofsd socket |
| `-device vhost-user-fs-pci,tag=myfs` | Creates virtio-fs device with tag "myfs" |

### Step 5: Mount virtio-fs in the Guest

Once the guest boots, mount the shared filesystem:

```bash
# Create mount point
mkdir -p /mnt/shared

# Mount virtio-fs (tag must match QEMU's tag parameter)
mount -t virtiofs myfs /mnt/shared

# Verify the mount
ls -la /mnt/shared
cat /mnt/shared/hello.txt
```

Expected output:

```
Hello from host!
```

## Usage Examples

### Example 1: Basic File Operations

**In Guest VM:**

```bash
# Read file from host
cat /mnt/shared/hello.txt

# Create a new file
echo "Created from guest" > /mnt/shared/from_guest.txt

# Create a directory
mkdir /mnt/shared/guest_dir

# Copy files
cp /etc/hostname /mnt/shared/guest_dir/
```

**Verify on Host:**

```bash
ls -la /tmp/shared/
cat /tmp/shared/from_guest.txt
```

### Example 2: Real-time File Sharing

This demonstrates real-time synchronization between host and guest.

**Terminal 1 (Host) - Watch for changes:**

```bash
watch -n 1 'ls -la /tmp/shared/'
```

**Terminal 2 (Guest) - Create files:**

```bash
for i in {1..5}; do
    echo "File $i content" > /mnt/shared/file_$i.txt
    sleep 1
done
```

You'll see files appearing on the host in real-time.

### Example 3: Development Workflow

Share a source code directory for development:

**Host:**

```bash
# Share your project directory
./passthrough -socket /tmp/dev.sock -source /home/user/myproject
```

**QEMU:**

```bash
qemu-system-x86_64 \
    ... \
    -chardev socket,id=dev,path=/tmp/dev.sock \
    -device vhost-user-fs-pci,chardev=dev,tag=devfs \
    ...
```

**Guest:**

```bash
mount -t virtiofs devfs /workspace
cd /workspace
# Edit files, compile, test - all changes visible on host
make build
```

### Example 4: Container Image Sharing

Share container images or OCI bundles:

**Host:**

```bash
./passthrough -socket /tmp/images.sock -source /var/lib/containers/storage
```

**Guest:**

```bash
mount -t virtiofs images /var/lib/containers/storage
podman images  # Can now see host's container images
```

## Advanced Configuration

### Running with Systemd

Create `/etc/systemd/system/virtiofsd.service`:

```ini
[Unit]
Description=Virtio-FS Passthrough Daemon
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/passthrough -socket /run/virtiofsd/vfsd.sock -source /data/shared
RuntimeDirectory=virtiofsd
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Start the service:

```bash
systemctl daemon-reload
systemctl enable --now virtiofsd
```

### Multiple Shared Directories

Run multiple passthrough instances for different directories:

```bash
# Instance 1: Share home directory
./passthrough -socket /tmp/home.sock -source /home/user &

# Instance 2: Share data directory  
./passthrough -socket /tmp/data.sock -source /data &
```

QEMU with multiple virtio-fs devices:

```bash
qemu-system-x86_64 \
    ... \
    -chardev socket,id=home,path=/tmp/home.sock \
    -device vhost-user-fs-pci,chardev=home,tag=homefs \
    -chardev socket,id=data,path=/tmp/data.sock \
    -device vhost-user-fs-pci,chardev=data,tag=datafs \
    ...
```

Guest mounts:

```bash
mount -t virtiofs homefs /home
mount -t virtiofs datafs /data
```

### Auto-mount in Guest (fstab)

Add to guest's `/etc/fstab`:

```
myfs    /mnt/shared    virtiofs    defaults,nofail    0    0
```

## Troubleshooting

### Socket Permission Denied

```
Error: dial unix /tmp/vfsd.sock: connect: permission denied
```

**Solution:** Ensure QEMU has read/write access to the socket:

```bash
chmod 777 /tmp/vfsd.sock
# Or run QEMU as the same user that started passthrough
```

### Mount Fails with "No such device"

```
mount: /mnt/shared: unknown filesystem type 'virtiofs'.
```

**Solution:** Load the virtiofs kernel module in guest:

```bash
modprobe virtiofs
```

Or ensure your guest kernel has `CONFIG_VIRTIO_FS=y`.

### Connection Refused

```
qemu-system-x86_64: -chardev socket,id=vfsd,path=/tmp/vfsd.sock: 
Failed to connect socket /tmp/vfsd.sock: Connection refused
```

**Solution:** Start the passthrough daemon before QEMU:

```bash
# Start passthrough first
./passthrough -socket /tmp/vfsd.sock -source /tmp/shared &

# Wait for socket to be created
sleep 1

# Then start QEMU
qemu-system-x86_64 ...
```

### QEMU Memory Backend Error

```
qemu-system-x86_64: -object memory-backend-memfd: memfd_create failed
```

**Solution:** Ensure your kernel supports memfd (Linux 3.17+) and you have sufficient permissions:

```bash
# Check if memfd is available
ls /proc/sys/kernel/memfd_noexec 2>/dev/null && echo "memfd supported"
```

### Performance Issues

If you experience slow file operations:

1. **Use DAX (Direct Access)** for memory-mapped I/O:

```bash
mount -t virtiofs -o dax myfs /mnt/shared
```

2. **Increase QEMU memory** for better caching:

```bash
-m 8G
-object memory-backend-memfd,id=mem,size=8G,share=on
```

## Cleanup

### Stop the Passthrough Daemon

```bash
# If running in foreground
Ctrl+C

# If running in background
pkill passthrough

# Remove socket file
rm -f /tmp/vfsd.sock
```

### Unmount in Guest

```bash
umount /mnt/shared
```

## References

- [QEMU virtio-fs documentation](https://qemu.readthedocs.io/en/latest/tools/virtiofsd.html)
- [virtio-fs specification](https://virtio-fs.gitlab.io/)
- [Linux virtiofs documentation](https://www.kernel.org/doc/html/latest/filesystems/virtiofs.html)
