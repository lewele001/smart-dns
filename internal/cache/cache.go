package cache

import (
	"container/list"
	"sync"
	"time"
)

// Cache DNS响应缓存（LRU）
type Cache struct {
	maxSize  int
	items    map[string]*cacheEntry
	lruList  *list.List
	mu       sync.RWMutex
	enabled  bool
}

// cacheEntry 缓存条目
type cacheEntry struct {
	key        string
	ip         string
	ttl        uint32
	expireTime time.Time
	element    *list.Element
}

// NewCache 创建缓存
func NewCache(maxSize int, enabled bool) *Cache {
	return &Cache{
		maxSize: maxSize,
		items:   make(map[string]*cacheEntry),
		lruList: list.New(),
		enabled: enabled,
	}
}

// Get 获取缓存
func (c *Cache) Get(domain, clientIP string) (string, uint32, bool) {
	if !c.enabled {
		return "", 0, false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	key := domain + "|" + clientIP
	entry, ok := c.items[key]
	if !ok {
		return "", 0, false
	}

	// 检查是否过期
	if time.Now().After(entry.expireTime) {
		c.removeEntry(entry)
		return "", 0, false
	}

	// 更新LRU
	c.lruList.MoveToFront(entry.element)

	return entry.ip, entry.ttl, true
}

// Set 设置缓存
func (c *Cache) Set(domain, clientIP, ip string, ttl uint32) {
	if !c.enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	key := domain + "|" + clientIP

	// 如果已存在，更新
	if entry, ok := c.items[key]; ok {
		entry.ip = ip
		entry.ttl = ttl
		entry.expireTime = time.Now().Add(time.Duration(ttl) * time.Second)
		c.lruList.MoveToFront(entry.element)
		return
	}

	// 如果缓存已满，删除最旧的
	if c.lruList.Len() >= c.maxSize {
		oldest := c.lruList.Back()
		if oldest != nil {
			c.removeEntry(oldest.Value.(*cacheEntry))
		}
	}

	// 添加新条目
	entry := &cacheEntry{
		key:        key,
		ip:         ip,
		ttl:        ttl,
		expireTime: time.Now().Add(time.Duration(ttl) * time.Second),
	}
	entry.element = c.lruList.PushFront(entry)
	c.items[key] = entry
}

// removeEntry 删除条目
func (c *Cache) removeEntry(entry *cacheEntry) {
	delete(c.items, entry.key)
	c.lruList.Remove(entry.element)
}

// Clear 清空缓存
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*cacheEntry)
	c.lruList = list.New()
}

// Size 返回当前缓存大小
func (c *Cache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

// StartCleanup 启动过期清理协程
func (c *Cache) StartCleanup(interval time.Duration) {
	if !c.enabled {
		return
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			c.cleanup()
		}
	}()
}

// cleanup 清理过期条目
func (c *Cache) cleanup() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	var toRemove []*cacheEntry

	for _, entry := range c.items {
		if now.After(entry.expireTime) {
			toRemove = append(toRemove, entry)
		}
	}

	for _, entry := range toRemove {
		c.removeEntry(entry)
	}
}
