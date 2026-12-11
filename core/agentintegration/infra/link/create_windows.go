//go:build windows

package link

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const ioReparseTagMountPoint = 0xA0000003

// Create creates a directory link at linkPath pointing to target. It prefers
// a junction (mount point), which works without administrator privileges or
// developer mode, and falls back to a real symlink when junction creation
// fails (e.g. non-NTFS volumes). The caller falls back to copying when both
// forms fail.
func Create(target, linkPath string) error {
	if !filepath.IsAbs(target) {
		return fmt.Errorf("link target must be absolute: %s", target)
	}
	if err := createJunction(target, linkPath); err == nil {
		return nil
	}
	return os.Symlink(target, linkPath)
}

func createJunction(target, linkPath string) error {
	if err := os.MkdirAll(linkPath, 0o755); err != nil {
		return err
	}

	pathPtr, err := windows.UTF16PtrFromString(linkPath)
	if err != nil {
		return err
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		_ = os.Remove(linkPath)
		return err
	}
	defer windows.CloseHandle(handle)

	buf, err := mountPointReparseBuffer(target)
	if err != nil {
		_ = os.Remove(linkPath)
		return err
	}
	var returned uint32
	if err := windows.DeviceIoControl(
		handle,
		windows.FSCTL_SET_REPARSE_POINT,
		&buf[0],
		uint32(len(buf)),
		nil,
		0,
		&returned,
		nil,
	); err != nil {
		_ = os.Remove(linkPath)
		return err
	}
	return nil
}

// mountPointReparseBuffer builds a REPARSE_DATA_BUFFER whose path buffer holds
// the substitute name ("\??\<target>") followed by the print name, each
// null-terminated UTF-16.
func mountPointReparseBuffer(target string) ([]byte, error) {
	substitute := `\??\` + filepath.Clean(target)
	printName := filepath.Clean(target)

	subUTF16, err := utf16FromString(substitute)
	if err != nil {
		return nil, err
	}
	printUTF16, err := utf16FromString(printName)
	if err != nil {
		return nil, err
	}

	subBytes := len(subUTF16) * 2
	printBytes := len(printUTF16) * 2
	// header (8) + name offsets/lengths (8) + path buffer with null terminators
	dataLen := 8 + subBytes + 2 + printBytes + 2
	buf := make([]byte, 8+dataLen)

	binary.LittleEndian.PutUint32(buf[0:], ioReparseTagMountPoint)
	binary.LittleEndian.PutUint16(buf[4:], uint16(dataLen))
	// buf[6:8] reserved = 0
	binary.LittleEndian.PutUint16(buf[8:], 0)                       // SubstituteNameOffset
	binary.LittleEndian.PutUint16(buf[10:], uint16(subBytes))       // SubstituteNameLength
	binary.LittleEndian.PutUint16(buf[12:], uint16(subBytes+2))     // PrintNameOffset
	binary.LittleEndian.PutUint16(buf[14:], uint16(printBytes))     // PrintNameLength

	offset := 16
	for _, unit := range subUTF16 {
		binary.LittleEndian.PutUint16(buf[offset:], unit)
		offset += 2
	}
	offset += 2 // null terminator
	for _, unit := range printUTF16 {
		binary.LittleEndian.PutUint16(buf[offset:], unit)
		offset += 2
	}
	return buf, nil
}

func utf16FromString(s string) ([]uint16, error) {
	for _, r := range s {
		if r == 0 {
			return nil, fmt.Errorf("invalid path containing NUL: %q", s)
		}
	}
	return utf16.Encode([]rune(s)), nil
}