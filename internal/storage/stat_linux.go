package storage

import (
	"fmt"
	"syscall"
)

// From linux/magic.h.
var types = map[uint32]string{
	0x6969: "nfs", 0x517B: "smb", 0xFE534D42: "smb", 0xFF534D42: "cifs", 0x65735546: "fuse", 0x00C36400: "ceph",
	0x01021997: "9p", 0x5346414F: "afs", 0xEF53: "ext4", 0x58465342: "xfs", 0x9123683E: "btrfs", 0x2FC12FC1: "zfs",
	0xF2F52010: "f2fs", 0xCA451A4E: "bcachefs", 0x794C7630: "overlay", 0x01021994: "tmpfs",
}

func stat(path string) (usage, error) {
	var fs syscall.Statfs_t
	var st syscall.Stat_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return usage{}, err
	}
	if err := syscall.Stat(path, &st); err != nil {
		return usage{}, err
	}
	block := uint64(fs.Frsize)
	if block == 0 {
		block = uint64(fs.Bsize)
	}
	kind := types[uint32(fs.Type)]
	if kind == "" {
		kind = fmt.Sprintf("type %#x", uint32(fs.Type))
	}
	return usage{used: (fs.Blocks - fs.Bfree) * block, total: fs.Blocks * block, kind: kind, device: uint64(st.Dev)}, nil
}

// Own measures the disk this program runs on.
func Own() (used, total uint64, ok bool) {
	u, err := stat("/")
	return u.used, u.total, err == nil && u.total > 0
}
