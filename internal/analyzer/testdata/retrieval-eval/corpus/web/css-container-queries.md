---
title: "CSS container queries"
summary: "Component-level responsive rules based on container width."
tags: [css, responsive, layout]
---

CSS container queries let a component respond to its parent container width
instead of the viewport. Declare `container-type: inline-size` on the wrapper
and write `@container (min-width: 30rem)` rules inside the component.

Container queries coexist with cascade layer ordering; see
[CSS cascade layers](css-cascade.md). For page structure use
[Semantic HTML landmarks](html-semantics.md).
