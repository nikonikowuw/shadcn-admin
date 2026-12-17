import { describe, expect, it } from "vitest";
import { resolveApiErrorMessage, resolveFieldErrorMessage } from "./error-message";
import i18n, { setAppLocale } from "./index";

describe("i18n error message resolution", () => {
  it("translates known backend error codes using active UI locale", async () => {
    await setAppLocale("zh-CN");
    expect(
      resolveApiErrorMessage(
        { code: "AUTH_INVALID_CREDENTIALS", message: "fallback msg" },
        i18n.t.bind(i18n),
      ),
    ).toBe("邮箱或密码错误");

    await setAppLocale("en-US");
    expect(
      resolveApiErrorMessage(
        { code: "AUTH_INVALID_CREDENTIALS", message: "fallback msg" },
        i18n.t.bind(i18n),
      ),
    ).toBe("Invalid email or password");
  });

  it("falls back to backend localized message when frontend lacks a new error code", async () => {
    await setAppLocale("zh-CN");
    expect(
      resolveApiErrorMessage(
        { code: "NEW_FUTURE_BACKEND_CODE", message: "后端返回的中文兜底错误" },
        i18n.t.bind(i18n),
      ),
    ).toBe("后端返回的中文兜底错误");
  });

  it("translates field validation tags with params", async () => {
    await setAppLocale("zh-CN");
    expect(resolveFieldErrorMessage("min", "8", i18n.t.bind(i18n))).toBe("长度不能少于 8 个字符");
  });
});
