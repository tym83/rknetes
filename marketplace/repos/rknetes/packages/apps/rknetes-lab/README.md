# RKNetes Lab

Five exercises that run the code of the RKNetes agencies in the browser. Each has a goal and a button that checks what you have reached.

| Exercise | What you do | Whose code it runs |
|---|---|---|
| Slowing down t.co | Correct a pattern that slows down a payment service and a forum as well | the throttling controller |
| The whitelist | Get a payment through a whitelist that ignores dependencies and has room for three | the whitelist controller |
| One smuggled endpoint | Find what closed a public service, and open it again with the check still on | the whitelist controller |
| The inherited address | Free a Pod that was given a blocked address | the registry controller |
| Advertising on success | Get three Events past the rule that a success is an advertisement | the admission server |

The controllers and the admission server are compiled to WebAssembly from this repository without changes, and work with an API in the memory of the page. No cluster is needed. Whether a connection is open is computed from the Cilium policies that the controllers write; the lab has no network. Nothing is loaded from other hosts, and your progress stays in your browser.

Leave `host` empty to reach the labs through the Service `rknetes-lab-<name>`, or set it to publish them through an Ingress.
