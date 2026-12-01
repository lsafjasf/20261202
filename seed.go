package main

// SeedDemo 在状态为空时写入一门演示课程，便于直接走通完整操作路径。
func SeedDemo(s *Store) error {
	s.mu.RLock()
	empty := len(s.courses) == 0
	s.mu.RUnlock()
	if !empty {
		return nil
	}

	c, err := s.CreateCourse("网络基础入门（演示课程）")
	if err != nil {
		return err
	}
	chapters := []struct {
		title   string
		content string
	}{
		{
			title: "第一章 OSI 参考模型",
			content: "OSI 参考模型把网络通信划分为七层结构，从下到上依次是物理层、数据链路层、网络层、传输层、会话层、表示层和应用层。" +
				"传输层负责端到端的可靠数据传输，常见协议包括 TCP 与 UDP。网络层的核心设备是路由器，它依据 IP 地址进行分组转发。" +
				"数据链路层通过 MAC 地址在局域网内完成帧的寻址与交付，交换机是该层的典型设备。",
		},
		{
			title: "第二章 TCP 与 UDP",
			content: "TCP 是面向连接的可靠传输协议，通信前需要通过三次握手建立连接，并使用序列号与确认重传机制保证数据有序到达。" +
				"UDP 是无连接的轻量传输协议，不保证可靠交付，但首部开销小、时延低，适合视频会议与实时直播场景。" +
				"流量控制与拥塞控制是 TCP 保证网络稳定性的两项关键机制，接收方通过滑动窗口通告自己的处理能力。",
		},
	}
	for _, ch := range chapters {
		if _, err := s.AddChapter(c.ID, ch.title, ch.content); err != nil {
			return err
		}
	}
	return nil
}
