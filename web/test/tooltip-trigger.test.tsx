import { expect, test } from "bun:test";
import { forwardRef, useImperativeHandle } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Plus } from "lucide-react";

import { IconButton } from "../src/components/ui/base/buttons";
import { Tooltip } from "../src/components/ui/base/tooltip";

test("tooltip gives native and custom controls one real focus target", () => {
    for (const child of [<button aria-label="新增">+</button>, <IconButton icon={Plus} aria-label="新增" />]) {
        const markup = renderToStaticMarkup(<Tooltip title="新增节点">{child}</Tooltip>);
        expect(markup).toMatch(/<button[^>]*tabindex="0"/);
        expect(markup).not.toMatch(/<span[^>]*tabindex=/);
    }
});

test("tooltip preserves explicit tab order and disabled controls", () => {
    const excluded = renderToStaticMarkup(
        <Tooltip title="说明">
            <button tabIndex={-1}>操作</button>
        </Tooltip>,
    );
    expect(excluded).toMatch(/<button[^>]*tabindex="-1"/);
    const disabled = renderToStaticMarkup(
        <Tooltip title="不可操作">
            <button disabled>操作</button>
        </Tooltip>,
    );
    expect(disabled).toMatch(/<button[^>]*disabled/);
    expect(disabled).not.toContain('tabindex="0"');
});

test("tooltip wraps imperative-handle third-party controls in a DOM span to prevent React #185 ref loops", () => {
    const ImperativeInput = forwardRef<{ focus: () => void }, { label: string }>(function ImperativeInput({ label }, ref) {
        useImperativeHandle(ref, () => ({ focus: () => {} }));
        return <input aria-label={label} defaultValue="1" />;
    });
    const markup = renderToStaticMarkup(
        <Tooltip title="文本生成份数">
            <ImperativeInput label="份数" />
        </Tooltip>,
    );
    expect(markup).toMatch(/<span class="inline-flex"[^>]*><input aria-label="份数"/);
});
