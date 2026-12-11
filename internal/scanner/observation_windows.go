package scanner

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	scannerpcap "nte-optimizer/internal/scanner/pcap"
)

var (
	observationReceivers sync.Map
	observationID        atomic.Uintptr
	observationCallback  = windows.NewCallback(observePacketMonitorPacket)
)

type packetMonitorDescriptor struct {
	data                       unsafe.Pointer
	size                       uint32
	_                          uint32 // Metadata offset in the Windows descriptor.
	packetOffset, packetLength uint32
	missedWrites, missedReads  uint32
}

type packetMonitorStreamConfig struct {
	context, event, data         uintptr
	bufferMultiplier, truncation uint16
}

type observationReceiver struct {
	packets chan packet
	dropped atomic.Bool
	mu      sync.Mutex
	closed  bool
}

//go:uintptrescapes
func packetMonitorCall(procs map[string]*windows.LazyProc, name string, args ...uintptr) error {
	result, _, _ := procs[name].Call(args...)
	if int32(result) < 0 {
		return fmt.Errorf("PacketMonitor%s HRESULT %#x", name, uint32(result))
	}
	return nil
}

func observePacketMonitorPacket(id uintptr, descriptor *packetMonitorDescriptor) uintptr {
	value, ok := observationReceivers.Load(id)
	if !ok || descriptor == nil {
		return 0
	}
	receiver := value.(*observationReceiver)
	if descriptor.missedReads != 0 || descriptor.missedWrites != 0 {
		receiver.dropped.Store(true)
	}
	offset, length := descriptor.packetOffset, descriptor.packetLength
	if descriptor.data == nil || offset > descriptor.size || length > descriptor.size-offset || length > 9000 {
		receiver.dropped.Store(true)
		return 0
	}
	frame := scannerpcap.NormalizePacketMonitorFrame(unsafe.Slice((*byte)(unsafe.Add(descriptor.data, offset)), length))
	if !scannerPacket(frame) || frame[23] != 17 {
		return 0
	}
	p := packet{ts: observationTimestamp(time.Now()), data: append([]byte(nil), frame...)}
	receiver.mu.Lock()
	defer receiver.mu.Unlock()
	if receiver.closed {
		return 0
	}
	select {
	case receiver.packets <- p:
	default:
		receiver.dropped.Store(true)
	}
	return 0
}

func openObservationStream() (observationStream, error) {
	dll := windows.NewLazySystemDLL("pktmonapi.dll")
	procs := make(map[string]*windows.LazyProc)
	for _, name := range []string{
		"Initialize", "Uninitialize", "CreateLiveSession", "CloseSessionHandle",
		"EnumDataSources", "AddSingleDataSourceToSession", "CreateRealtimeStream",
		"CloseRealtimeStream", "AttachOutputToSession", "SetSessionActive",
	} {
		proc := dll.NewProc("PacketMonitor" + name)
		if err := proc.Find(); err != nil {
			return observationStream{}, err
		}
		procs[name] = proc
	}
	var handle, session, stream uintptr
	id := observationID.Add(1)
	receiver := &observationReceiver{packets: make(chan packet, 1024)}
	observationReceivers.Store(id, receiver)
	cleanup := func() {
		if stream != 0 {
			procs["CloseRealtimeStream"].Call(stream)
		}
		if session != 0 {
			procs["CloseSessionHandle"].Call(session)
		}
		if handle != 0 {
			procs["Uninitialize"].Call(handle)
		}
		observationReceivers.Delete(id)
		receiver.mu.Lock()
		receiver.closed = true
		close(receiver.packets)
		receiver.mu.Unlock()
	}
	success := false
	defer func() {
		if !success {
			cleanup()
		}
	}()
	if err := packetMonitorCall(procs, "Initialize", 0x10000, 0, uintptr(unsafe.Pointer(&handle))); err != nil {
		return observationStream{}, err
	}
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("NTE Optimizer observation %d", windows.GetCurrentProcessId()))
	if err != nil {
		return observationStream{}, err
	}
	err = packetMonitorCall(procs, "CreateLiveSession", handle, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&session)))
	runtime.KeepAlive(name)
	if err != nil {
		return observationStream{}, err
	}
	var size uintptr
	const networkInterfaces = 1
	// The first call supplies the buffer size even when it reports insufficient space.
	procs["EnumDataSources"].Call(handle, networkInterfaces, 0, 0, uintptr(unsafe.Pointer(&size)), 0)
	if size < unsafe.Sizeof(uintptr(0)) || size > 1<<20 {
		return observationStream{}, fmt.Errorf("invalid Packet Monitor data source list size")
	}
	buffer := make([]byte, size)
	if err := packetMonitorCall(procs, "EnumDataSources", handle, networkInterfaces, 0, size, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buffer[0]))); err != nil {
		return observationStream{}, err
	}
	count := int(*(*uint32)(unsafe.Pointer(&buffer[0])))
	word := int(unsafe.Sizeof(uintptr(0)))
	if count <= 0 || count > (len(buffer)-word)/word {
		return observationStream{}, fmt.Errorf("invalid Packet Monitor network interface count")
	}
	sources := unsafe.Slice((**byte)(unsafe.Pointer(&buffer[word])), count)
	for _, source := range sources {
		if err := packetMonitorCall(procs, "AddSingleDataSourceToSession", session, uintptr(unsafe.Pointer(source))); err != nil {
			return observationStream{}, err
		}
	}
	runtime.KeepAlive(buffer)
	config := packetMonitorStreamConfig{context: id, data: observationCallback, bufferMultiplier: 10, truncation: 9000}
	if err := packetMonitorCall(procs, "CreateRealtimeStream", handle, uintptr(unsafe.Pointer(&config)), uintptr(unsafe.Pointer(&stream))); err != nil {
		return observationStream{}, err
	}
	if err := packetMonitorCall(procs, "AttachOutputToSession", session, stream); err != nil {
		return observationStream{}, err
	}
	if err := packetMonitorCall(procs, "SetSessionActive", session, 1); err != nil {
		return observationStream{}, err
	}
	success = true
	return observationStream{packets: receiver.packets, dropped: receiver.dropped.Load, stop: cleanup}, nil
}
