import { Form, InputNumber, Select, Switch } from "antd";
import { MediaProbeButton } from "./probe-button";

export function MediaDeliveryControls() {
    return (
        <div className="admin-storage-form-section">
            <div className="admin-storage-form-section-heading">
                <div>
                    <h3>媒体访问线路（R2 / 服务器）</h3>
                    <p>只选择网络取数线路，保留现有浏览器缓存。服务器按需从 R2 获取，临时保存固定四小时。</p>
                </div>
            </div>
            <div className="admin-storage-form-grid">
                <Form.Item name={["mediaDelivery", "enabled"]} label="启用网络探测与服务器加速" valuePropName="checked" extra="关闭时沿用对象存储直连；已有本地媒体缓存照常使用。">
                    <Switch />
                </Form.Item>
                <Form.Item name={["mediaDelivery", "networkProbeEnabled"]} label="自动探测用户网络" valuePropName="checked" extra="开启时按延迟选择线路，关闭时使用固定线路。">
                    <Switch />
                </Form.Item>
                <Form.Item name={["mediaDelivery", "manualRoute"]} label="关闭探测时的固定线路">
                    <Select
                        options={[
                            { value: "r2", label: "直连 R2" },
                            { value: "server", label: "服务器临时中转" },
                        ]}
                    />
                </Form.Item>
                <Form.Item name={["mediaDelivery", "latencyThresholdMs"]} label="R2 探测延迟阈值（ms）" rules={[{ required: true, type: "number", min: 100, max: 10000 }]} extra="超过该值或探测失败时选择服务器。">
                    <InputNumber min={100} max={10000} precision={0} />
                </Form.Item>
                <Form.Item name={["mediaDelivery", "probeTimeoutMs"]} label="探测超时（ms）" rules={[{ required: true, type: "number", min: 101, max: 30000 }]} extra="必须大于探测延迟阈值。">
                    <InputNumber min={101} max={30000} precision={0} />
                </Form.Item>
                <Form.Item
                    name={["mediaDelivery", "routeDecisionTtlSeconds"]}
                    label="浏览器线路记忆时间（秒）"
                    rules={[{ required: true, type: "number", min: 60, max: 86400 }]}
                    extra="只记忆线路，不改变浏览器文件缓存。有效期内本地未命中继续沿用该线路，访问不续期。"
                >
                    <InputNumber min={60} max={86400} precision={0} />
                </Form.Item>
            </div>
            <MediaProbeButton />
        </div>
    );
}
