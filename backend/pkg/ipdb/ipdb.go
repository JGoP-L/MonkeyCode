package ipdb

import (
	"embed"
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"

	"github.com/chaitin/MonkeyCode/backend/domain"
)

//go:embed ip2region.xdb
var ipdbFiles embed.FS

type IPDB struct {
	searcher *xdb.Searcher
	logger   *slog.Logger
}

func NewIPDB(logger *slog.Logger) (*IPDB, error) {
	cBuff, err := xdb.LoadContentFromFS(ipdbFiles, "ip2region.xdb")
	if err != nil {
		return nil, fmt.Errorf("load xdb index failed: %w", err)
	}
	searcher, err := xdb.NewWithBuffer(cBuff)
	if err != nil {
		return nil, fmt.Errorf("new xdb reader failed: %w", err)
	}
	return &IPDB{searcher: searcher, logger: logger.With("module", "ipdb")}, nil
}

// safeSearchByStr 安全地调用SearchByStr，捕获可能的panic
func (a *IPDB) safeSearchByStr(ip string) (region string, err error) {
	defer func() {
		if r := recover(); r != nil {
			a.logger.Error("Panic recovered in IP search", "ip", ip, "panic", r)
			err = fmt.Errorf("panic in IP search: %v", r)
		}
	}()

	region, err = a.searcher.SearchByStr(ip)
	return region, err
}

func (a *IPDB) Lookup(ip string) (*domain.IPAddress, error) {
	a.logger.Info("IPDB Lookup called", "original_ip", ip, "ip_length", len(ip))

	// 清理 IP 地址，移除端口号
	cleanIP := ip
	if host, _, err := net.SplitHostPort(ip); err == nil {
		cleanIP = host
		a.logger.Info("Extracted host from IP:Port", "original", ip, "cleaned", cleanIP)
	}

	// 验证 IP 地址格式
	parsedIP := net.ParseIP(cleanIP)
	if parsedIP == nil {
		return nil, fmt.Errorf("invalid IP address: %s (cleaned: %s)", ip, cleanIP)
	}

	// 检查是否为IPv6地址，ip2region可能不支持IPv6
	if parsedIP.To4() == nil {
		return &domain.IPAddress{
			IP:       cleanIP,
			Country:  "未知",
			Province: "未知",
			City:     "未知",
		}, nil
	}

	// 检查是否为本地地址或私有地址
	if parsedIP.IsLoopback() || parsedIP.IsPrivate() {
		return &domain.IPAddress{
			IP:       cleanIP,
			Country:  "本地",
			Province: "本地",
			City:     "本地",
		}, nil
	}

	// 使用安全的查询函数来避免panic
	region, err := a.safeSearchByStr(cleanIP)
	if err != nil {
		return nil, fmt.Errorf("search ip failed: %w", err)
	}
	ipInfo := strings.Split(region, "|")
	if len(ipInfo) != 5 {
		return nil, fmt.Errorf("invalid ip info: %s", region)
	}
	country := ipInfo[0]
	province := ipInfo[2]
	city := ipInfo[3]
	if country == "0" {
		country = "未知"
	}
	if province == "0" {
		province = "未知"
	}
	if city == "0" {
		city = "未知"
	}
	return &domain.IPAddress{
		IP:       cleanIP,
		Country:  country,
		Province: province,
		City:     city,
	}, nil
}
