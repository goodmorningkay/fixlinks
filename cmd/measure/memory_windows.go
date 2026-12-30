package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// PROCESS_MEMORY_COUNTERS_EX2, Windows 10/11 22H2 with the September 2023 update.
type counters struct {
	size, faults                                                     uint32
	peakWorkingSet, workingSet                                       uintptr
	pools                                                            [4]uintptr
	pageFile, peakPageFile, private, privateWorkingSet, sharedCommit uintptr
}

type idleResult struct {
	Samples           int     `json:"samples"`
	PeakProcesses     int     `json:"peakProcesses"`
	CPUSeconds        float64 `json:"cpuSeconds"`
	PrivateWorkingSet uint64  `json:"medianPrivateWorkingSetBytes,omitempty"`
	PrivateBytes      uint64  `json:"medianPrivateBytes,omitempty"`
	PeakPrivateBytes  uint64  `json:"peakPrivateBytes,omitempty"`
}

func matchingProcesses(image string) ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var ids []uint32
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), image) {
			ids = append(ids, entry.ProcessID)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return ids, nil
}

func ticks(t windows.Filetime) uint64 {
	return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime)
}

func processStats(id uint32) (counters, uint64, error) {
	var c counters
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, id)
	if err != nil {
		return c, 0, err
	}
	defer windows.CloseHandle(handle)
	var born, died, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &born, &died, &kernel, &user); err != nil {
		return c, 0, err
	}
	c.size = uint32(unsafe.Sizeof(c))
	if ok, _, err := getMemory.Call(uintptr(handle), uintptr(unsafe.Pointer(&c)), uintptr(c.size)); ok == 0 {
		return c, 0, err
	}
	return c, ticks(kernel) + ticks(user), nil
}

func sampleIdle(image string, duration time.Duration) (*idleResult, error) {
	stats := &idleResult{}
	var resident, committed []uint64
	var cpu uint64
	previous := map[uint32]uint64{}
	start := time.Now()
	for {
		ids, err := matchingProcesses(image)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, errors.New("no matching process")
		}
		stats.PeakProcesses = max(len(ids), stats.PeakProcesses)
		current := make(map[uint32]uint64, len(ids))
		var mem, private uint64
		for _, id := range ids {
			c, elapsed, err := processStats(id)
			if err != nil {
				// Silently dropping a helper would understate the app's cost.
				return nil, fmt.Errorf("cannot measure process %d: %w", id, err)
			}
			if prior, found := previous[id]; found && elapsed >= prior {
				cpu += elapsed - prior
			}
			current[id] = elapsed
			mem += uint64(c.privateWorkingSet)
			private += uint64(c.private)
		}
		previous = current
		resident = append(resident, mem)
		committed = append(committed, private)
		stats.Samples++
		if time.Since(start) >= duration {
			break
		}
		time.Sleep(time.Until(start.Add(time.Duration(stats.Samples) * time.Second)))
	}
	slices.Sort(resident)
	slices.Sort(committed)
	stats.CPUSeconds = float64(cpu) / 1e7
	stats.PrivateWorkingSet = median(resident)
	stats.PrivateBytes = median(committed)
	stats.PeakPrivateBytes = committed[len(committed)-1]
	return stats, nil
}
