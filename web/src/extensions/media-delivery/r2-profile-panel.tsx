import { useEffect, useState } from "react";
import { App, Button, Form, Input } from "antd";
import { Cloud } from "lucide-react";
import { http } from "@/services/api/request";
import type { AdminOSSSetting } from "@/services/api/auth";
import { SettingsSectionCard } from "@/pages/admin/components/admin-ui";

export function R2ProfilePanel({ onActivated }: { onActivated: () => void }) {
    const [form] = Form.useForm<Partial<AdminOSSSetting>>();
    const { message } = App.useApp();
    const [busy, setBusy] = useState(false);
    const [configured, setConfigured] = useState(false);
    const [error, setError] = useState("");
    useEffect(() => {
        let live = true;
        void http
            .get<{ setting: AdminOSSSetting }>("/admin/settings/oss/r2")
            .then(({ setting }) => {
                if (!live) return;
                form.setFieldsValue({ ...setting, accessKeySecret: "", sessionToken: "" });
                setConfigured(setting.hasAccessKeySecret);
            })
            .catch((e: unknown) => {
                if (live) setError(e instanceof Error ? e.message : "R2配置读取失败");
            });
        return () => {
            live = false;
        };
    }, [form]);
    const run = async (action: "save" | "test" | "activate" | "restore") => {
        setBusy(true);
        setError("");
        try {
            if (action === "restore") {
                await http.post("/admin/settings/oss/aliyun/restore", {});
                onActivated();
                message.success("已恢复保存的阿里云配置");
                return;
            }
            const values = await form.validateFields();
            const input = { ...values, enabled: true, provider: "s3", s3Preset: "r2", region: values.region || "auto", cdnAuthMode: "public", requireCDN: true, pathStyle: false };
            if (action === "test") {
                await http.post("/admin/settings/oss/r2/test", input);
                message.success("R2读写删除测试通过");
                return;
            }
            await http.patch("/admin/settings/oss/r2", input);
            setConfigured(true);
            form.setFieldValue("accessKeySecret", "");
            if (action === "activate") {
                await http.post("/admin/settings/oss/r2/activate", {});
                onActivated();
                message.success("已启用R2，阿里云配置已单独保留");
            } else message.success("R2配置已单独保存，当前默认存储未改变");
        } catch (e) {
            setError(e instanceof Error ? e.message : "R2操作失败");
        } finally {
            setBusy(false);
        }
    };
    return (
        <SettingsSectionCard icon={<Cloud className="size-4" />} title="独立保存的 Cloudflare R2 配置" description="R2与阿里云配置分别保存。保存不切换默认存储；启用前自动执行连接测试。">
            <Form form={form} layout="vertical" disabled={busy} initialValues={{ provider: "s3", s3Preset: "r2", region: "auto", cdnBaseUrl: "https://huabutv.gway.dev", pathPrefix: "open-ai-canvas", publicBaseUrl: "https://www.huabutv.com" }}>
                <div className="admin-storage-form-grid">
                    <Form.Item name="bucket" label="R2 Bucket" rules={[{ required: true }]}>
                        <Input />
                    </Form.Item>
                    <Form.Item name="endpoint" label="R2 S3 API Endpoint" rules={[{ required: true }, { type: "url" }]}>
                        <Input placeholder="https://账户ID.r2.cloudflarestorage.com" />
                    </Form.Item>
                    <Form.Item name="cdnBaseUrl" label="媒体访问域名" rules={[{ required: true }, { type: "url" }]}>
                        <Input />
                    </Form.Item>
                    <Form.Item name="region" label="Region">
                        <Input />
                    </Form.Item>
                    <Form.Item name="accessKeyId" label="Access Key ID" rules={[{ required: true }]}>
                        <Input autoComplete="off" />
                    </Form.Item>
                    <Form.Item name="accessKeySecret" label={configured ? "Secret Access Key（已配置，留空保留）" : "Secret Access Key"}>
                        <Input.Password autoComplete="new-password" />
                    </Form.Item>
                    <Form.Item name="pathPrefix" label="对象路径前缀">
                        <Input />
                    </Form.Item>
                    <Form.Item name="publicBaseUrl" label="平台访问地址">
                        <Input />
                    </Form.Item>
                </div>
            </Form>
            <p>浏览器公开媒体跨域与服务端读写授权分别配置；此处不返回Secret，也不开放匿名上传或删除。</p>
            {error ? <p role="alert">{error}</p> : null}
            <div className="flex flex-wrap gap-2">
                <Button loading={busy} onClick={() => void run("test")}>
                    测试R2读写删除
                </Button>
                <Button disabled={busy} onClick={() => void run("save")}>
                    保存R2配置
                </Button>
                <Button type="primary" disabled={busy} onClick={() => void run("activate")}>
                    启用为默认存储
                </Button>
                <Button disabled={busy} onClick={() => void run("restore")}>
                    恢复已保存的阿里云配置
                </Button>
            </div>
        </SettingsSectionCard>
    );
}
