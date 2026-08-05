package routing

import (
	"bufio"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"
)

type ipRange struct {
	start netip.Addr
	end   netip.Addr
}

type GeoDB struct {
	v4 []ipRange
	v6 []ipRange
}

func LoadGeoDB(paths ...string) (*GeoDB, error) {
	db := &GeoDB{}
	loaded := 0
	for _, path := range paths {
		if path == "" {
			continue
		}
		file, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("打开 GEOIP 数据失败: %w", err)
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			var start, end netip.Addr
			if len(fields) == 1 && strings.Contains(fields[0], "/") {
				prefix, err := netip.ParsePrefix(fields[0])
				if err != nil {
					continue
				}
				start = prefix.Masked().Addr()
				end = prefixLast(prefix)
			} else if len(fields) >= 2 {
				start, err = netip.ParseAddr(fields[0])
				if err != nil {
					continue
				}
				end, err = netip.ParseAddr(fields[1])
				if err != nil {
					continue
				}
			} else {
				continue
			}
			item := ipRange{start: start.Unmap(), end: end.Unmap()}
			if item.start.Is4() {
				db.v4 = append(db.v4, item)
			} else {
				db.v6 = append(db.v6, item)
			}
			loaded++
		}
		scanErr := scanner.Err()
		_ = file.Close()
		if scanErr != nil {
			return nil, fmt.Errorf("读取 GEOIP 数据失败: %w", scanErr)
		}
	}
	if loaded == 0 {
		return db, nil
	}
	sort.Slice(db.v4, func(i, j int) bool { return db.v4[i].start.Less(db.v4[j].start) })
	sort.Slice(db.v6, func(i, j int) bool { return db.v6[i].start.Less(db.v6[j].start) })
	return db, nil
}

func prefixLast(prefix netip.Prefix) netip.Addr {
	prefix = prefix.Masked()
	addr := prefix.Addr()
	bits := addr.BitLen() - prefix.Bits()
	bytes := append([]byte(nil), addr.AsSlice()...)
	for i := len(bytes) - 1; i >= 0 && bits > 0; i-- {
		set := bits
		if set > 8 {
			set = 8
		}
		bytes[i] |= byte((1 << set) - 1)
		bits -= set
	}
	last, _ := netip.AddrFromSlice(bytes)
	return last.Unmap()
}

func (db *GeoDB) Contains(ip netip.Addr) bool {
	if db == nil || !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	ranges := db.v6
	if ip.Is4() {
		ranges = db.v4
	}
	idx := sort.Search(len(ranges), func(i int) bool { return ip.Less(ranges[i].start) })
	if idx == 0 {
		return false
	}
	item := ranges[idx-1]
	return !ip.Less(item.start) && !item.end.Less(ip)
}
