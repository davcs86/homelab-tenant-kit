This is the kit as a tenant receives it: the reference tenant (`testdata/configs/api-ui-local-sso.yaml` with
`testdata/reference/overlay`), generated from this checkout, in the default grey palette.

**Progress.** Everything below is fixed: in v1.7.0, and the two points that waited for the owner (KIT-32, KIT-47) in
v1.8.0. The text that follows describes the kit as it was audited, v1.6.0; each finding says what was built.

The foundations hold. Fields, sheets, alerts, radio rows and dark mode are consistent, targets are large, and axe finds
nothing but on the two bare error pages. Those parts must be kept as they are.

What is weak is around them:

1. **Lists fail on the phone they were designed for.** Users and Access tokens are tables that push every action off the
   right edge, and a refused Disable is said where nobody is looking (KIT-01, KIT-02, KIT-33). The design system already
   asks for rows in a card. The sample that tenants copy has the same fault (KIT-26).
2. **There are no error pages** (KIT-03).
3. **The navigation does not say where you are**, and most of its entries have a hole where an icon belongs (KIT-04,
   KIT-05).
4. **The shell sets no page width**, so the kit's own pages break its two-column decision and every tenant invents one
   (KIT-06).
5. **Large text and a long name break a dialog** (KIT-42).
6. **One event has several sentences**, and actions change name between the button and the form (KIT-11, KIT-12).
7. **A lost save is announced as saved** when the session ended while a form was open (KIT-66).
8. **A stored save can be told as not saved** when its answer is lost (KIT-67).
9. **A form can be sent twice** while the server is slow, since nothing shows that a save is running (KIT-61). In a long
   sheet a failed save is told above the visible part (KIT-64).

Several findings are one missing component each: `Page`, a row form of
`Collapsible`, `EmptyState`, `ErrorScreen`, `FormActions`, `Fieldset` and `DevicesSection`.

Error states and toasts have views of their own (`…-err-…`, `…-toast-…`, `error-…`). Where the server could not be made to
fail safely its answer was simulated in the browser; the title says so. Not captured: the message for a copy that the
browser refuses. 200 % text was checked by script on the 39 screens without an error or a toast, and is pictured where
it breaks.

The reference tenant has no offline part. The screens named "offline" are trackstand's pictures of the kit's offline
code. The toast position and the two device lists come from glpbuddy and happybabytracker. Each of these views says so.

Not covered: Safari and Firefox, real devices, screen readers and the LDAP-only sign-in.
