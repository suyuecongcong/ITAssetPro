// 登录页初始化


function initLoginPage() {
  const body = document.body;
  const form = qs("#loginForm");
  const usernameInput = qs("#loginUsername");
  const passwordInput = qs("#loginPassword");
  const errorBox = qs("#loginError");
  const submitBtn = qs("#loginSubmit");
  const wecomBtn = qs("#wecomLoginBtn");
  const wecomWebBtn = qs("#wecomWebLoginBtn");
  const isEnabled = ((body.dataset.wecomEnabled || "").trim().toLowerCase());
  const isAuto = ((body.dataset.wecomAuto || "").trim().toLowerCase());
  const pwdEnabled = ((body.dataset.passwordEnabled || "").trim().toLowerCase());
  const wecomEnabled = ["1", "true", "yes", "on", "enabled"].includes(isEnabled);
  const wecomAuto = ["1", "true", "yes", "on", "enabled"].includes(isAuto);
  const passwordEnabled = ["1", "true", "yes", "on", "enabled"].includes(pwdEnabled) || pwdEnabled === "";

  if (wecomBtn && wecomEnabled) {
    wecomBtn.addEventListener("click", () => {
      window.location.href = "/login/wecom";
    });
  }
  if (wecomWebBtn && wecomEnabled) {
    wecomWebBtn.addEventListener("click", () => {
      window.location.href = "/login/wecom/web";
    });
  }
  if (wecomEnabled && wecomAuto) {
    window.location.href = "/login/wecom";
    return;
  }
  if (!passwordEnabled || !form) {
    return;
  }
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    toggle(errorBox, false);
    submitBtn.disabled = true;
    submitBtn.textContent = "登录中...";

    const payload = {
      username: usernameInput.value.trim(),
      password: passwordInput.value,
    };

    try {
      const response = await fetchJSON("/api/login", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = response.data;
      if (data && data.code === 0) {
        window.location.href = "/dashboard";
        return;
      }
      errorBox.textContent = (data && data.message) || "登录失败";
      toggle(errorBox, true);
    } catch (err) {
      errorBox.textContent = "网络错误，请重试";
      toggle(errorBox, true);
    } finally {
      submitBtn.disabled = false;
      submitBtn.textContent = "登 录";
    }
  });
}
