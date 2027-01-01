package mount

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/rclone/rclone/cmd/mountlib"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/vfs/vfscommon"

	"github.com/anducore/anducore-rdd/internal/providers"
)

// ErrNoMountSupport is returned when the binary was built without a
// filesystem backend (no -tags cmount / no CGO).
var ErrNoMountSupport = errors.New("mount: binary built without filesystem support (build with -tags cmount and CGO)")

// Spec describes one mount request.
type Spec struct {
	ID          string // unique mount id
	Remote      string // rclone remote spec: local path, "name:", or ":type,...:path" connection string
	MountPoint  string // "T:", "*" (auto letter, Windows) or directory path
	VolumeName  string // volume label shown to the OS
	ReadOnly    bool
	NetworkMode bool   // Windows: present as network drive instead of local disk
	CacheMode   string // "", "off", "minimal", "writes", "full"
}

// Info reports the state of an active mount.
type Info struct {
	ID         string
	Remote     string
	MountPoint string // actual mountpoint (resolved, e.g. auto letter)
	VolumeName string
	MountedOn  time.Time
}

type entry struct {
	spec Spec
	mnt  *mountlib.MountPoint
}

// Manager owns the set of active mounts for the daemon.
type Manager struct {
	mu     sync.Mutex
	mounts map[string]*entry
}

// NewManager creates an empty mount manager.
func NewManager() *Manager {
	return &Manager{mounts: map[string]*entry{}}
}

// Mount creates the rclone Fs for spec.Remote and mounts it at
// spec.MountPoint. It returns once the mount is live.
func (m *Manager) Mount(ctx context.Context, spec Spec) (Info, error) {
	if spec.ID == "" {
		return Info{}, errors.New("mount: spec.ID is required")
	}
	mountFn := resolveMountFn()
	if mountFn == nil {
		return Info{}, ErrNoMountSupport
	}

	spec.Remote = providers.SealRemote(providers.NormalizeRemote(spec.Remote))
	f, err := fs.NewFs(ctx, providers.UnsealRemote(spec.Remote))
	if err != nil {
		return Info{}, fmt.Errorf("mount %q: open remote %q: %w", spec.ID, spec.Remote, err)
	}

	mountOpt := mountlib.Opt
	mountOpt.VolumeName = spec.VolumeName
	mountOpt.NetworkMode = spec.NetworkMode

	vfsOpt := vfscommon.Opt
	vfsOpt.ReadOnly = spec.ReadOnly
	if spec.CacheMode != "" && spec.CacheMode != "off" {
		mode, err := parseCacheMode(spec.CacheMode)
		if err != nil {
			return Info{}, err
		}
		vfsOpt.CacheMode = mode
	} else {
		vfsOpt.CacheMode = vfscommon.CacheModeOff
	}

	mnt := mountlib.NewMountPoint(mountFn, spec.MountPoint, f, &mountOpt, &vfsOpt)
	mnt.Ctx = ctx

	m.mu.Lock()
	if _, dup := m.mounts[spec.ID]; dup {
		m.mu.Unlock()
		return Info{}, fmt.Errorf("mount: id %q already mounted", spec.ID)
	}
	m.mounts[spec.ID] = &entry{spec: spec, mnt: mnt}
	m.mu.Unlock()

	if _, err := mnt.Mount(); err != nil {
		m.mu.Lock()
		delete(m.mounts, spec.ID)
		m.mu.Unlock()
		return Info{}, fmt.Errorf("mount %q at %q: %w", spec.ID, spec.MountPoint, err)
	}

	go m.watch(spec.ID, mnt)

	fs.Logf(nil, "mounted %q at %q", providers.RedactRemote(spec.Remote), mnt.MountPoint)
	return m.infoFor(spec.ID, spec, mnt), nil
}

// watch removes the mount from the registry when its FUSE server exits
// (network loss, backend failure, external unmount).
func (m *Manager) watch(id string, mnt *mountlib.MountPoint) {
	err := <-mnt.ErrChan
	if err != nil {
		fs.Logf(nil, "mount %q died: %v", id, err)
	}
	m.mu.Lock()
	_, ok := m.mounts[id]
	delete(m.mounts, id)
	m.mu.Unlock()
	if ok {
		// still registered → died on its own; release VFS resources
		if uerr := mnt.Unmount(); uerr != nil {
			fs.Debugf(nil, "cleanup of dead mount %q: %v", id, uerr)
		}
	}
}

// Unmount tears down the mount with the given id.
func (m *Manager) Unmount(id string) error {
	m.mu.Lock()
	e, ok := m.mounts[id]
	if ok {
		delete(m.mounts, id)
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("mount: id %q not mounted", id)
	}
	return e.mnt.Unmount()
}

// List returns infos for all active mounts, sorted by ID.
func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	infos := make([]Info, 0, len(m.mounts))
	for id, e := range m.mounts {
		infos = append(infos, m.infoFor(id, e.spec, e.mnt))
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

func (m *Manager) infoFor(id string, spec Spec, mnt *mountlib.MountPoint) Info {
	return Info{
		ID:         id,
		Remote:     providers.RedactRemote(spec.Remote),
		MountPoint: mnt.MountPoint,
		VolumeName: spec.VolumeName,
		MountedOn:  mnt.MountedOn,
	}
}

func parseCacheMode(s string) (vfscommon.CacheMode, error) {
	var mode vfscommon.CacheMode
	if err := mode.Set(s); err != nil {
		return 0, fmt.Errorf("mount: invalid cache mode %q", s)
	}
	return mode, nil
}
