"use strict";
const containershipsLike = document.querySelector(".containerships-like");
if (containershipsLike) {
  containershipsLike.addEventListener("click", async () => {
    if (containershipsLike.disabled) return;
    const status = document.querySelector(".containerships-like-status");
    const liked = containershipsLike.getAttribute("aria-pressed") === "true" ? 0 : 1;
    containershipsLike.disabled = true;
    status.textContent = "";
    try {
      const response = await fetch(`/api/containerships/${containershipsLike.dataset.containershipId}/like`, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json" }, body: JSON.stringify({ liked })
      });
      if (response.status === 401) { window.location.assign("/containerships/auth"); return; }
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error || "Не удалось сохранить лайк");
      containershipsLike.setAttribute("aria-pressed", String(liked === 1));
      containershipsLike.setAttribute("aria-label", liked ? "Убрать лайк" : "Поставить лайк");
      containershipsLike.querySelector("span").textContent = liked ? "♥" : "♡";
      containershipsLike.querySelector("small").textContent = String(payload.data.like_count);
    } catch (error) {
      status.textContent = error.message || "Не удалось сохранить лайк. Повторите попытку.";
    } finally {
      containershipsLike.disabled = false;
    }
  });
}
