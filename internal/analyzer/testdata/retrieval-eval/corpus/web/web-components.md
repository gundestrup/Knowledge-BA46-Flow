---
title: "Web components and shadow DOM"
summary: "Encapsulating markup and styles in custom elements."
tags: [javascript, components, web-components]
---

A custom element registers a class and owns a shadow root for encapsulated
markup and CSS. Attributes provide the public API; events cross the shadow
boundary only when composed. Avoid inline scripts so a strict CSP still works.

Bundling custom elements follows
[ESM bundling and cache busting](js-bundling.md); styling them composes with
[CSS cascade layers](css-cascade.md).
