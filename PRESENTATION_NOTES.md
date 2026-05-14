# GoVPN — Speaker Notes

What to say on each slide, written for an audience that may not know what a
VPN is, what encryption does, or what Go is. Each section has an opening
hook, the explanation, an analogy or two, and a one-line transition into
the next slide.

---

## Slide 1 — Title (GoVPN)

> "Good morning. My project is called GoVPN. In one sentence: I built a
> Virtual Private Network — the same kind of software you have probably
> heard about as a 'VPN app' — but I built it entirely from scratch in a
> programming language called Go, without using any of the existing VPN
> libraries that most people would reach for."

Pause for a moment, then orient the audience with a simple analogy:

> "If the public internet is a crowded street where anyone can see what
> you're carrying, a VPN is like building a private, locked hallway through
> that street — your packages go through the same physical space, but
> nobody on the street can see inside. My project is the software that
> builds that hallway."

Transition: "Over the next ten minutes I'll show you how that hallway is
constructed, brick by brick."

---

## Slide 2 — Agenda

> "We'll cover six things, in this order. First, *why* anyone would build
> a VPN from scratch when you can download one in thirty seconds. Second,
> the overall architecture — the client, the server, and what runs on
> each. Third, the protocol I designed for the two sides to agree on a
> secret. Fourth, the cryptography under the hood. Fifth, the actual Go
> implementation choices. And finally, results and the lessons I learned."

Transition: "Let's start with the most reasonable question: why build
this at all?"

---

## Slide 3 — Problem & Motivation

> "A VPN is software that creates an encrypted tunnel between two
> computers. Everything an application sends — when you load a webpage,
> send a message, anything — goes into that tunnel scrambled, travels
> across the public internet looking like random noise, and gets
> unscrambled on the other end. Existing VPN tools do this beautifully,
> but they do it as a sealed black box: you call one function and a tunnel
> appears."

Then make the academic motivation concrete:

> "For a Master's project that misses the point. The interesting
> questions — how do two computers agree on a secret without ever
> transmitting it? how is each packet authenticated so an attacker can't
> tamper with it? how does the operating system route traffic into the
> tunnel? — are exactly the questions a black-box library hides from
> you. So I built every layer myself. The three numbers on the right
> say this: zero external VPN libraries, one hundred percent custom
> protocol, and Go was chosen because it gives me low-level systems
> control while also being memory-safe."

Transition: "So what does this thing actually look like as a system?"

---

## Slide 4 — System Architecture

> "There are two halves: a client and a server. They are actually the
> same program — one binary — with two different command-line modes.
> Both sides do something unusual at startup: they create a virtual
> network card called `tun0`. The operating system can't tell that this
> card is fake — it treats it exactly like a real Ethernet adapter."

Use a relatable analogy:

> "Think of tun0 as a magic mailbox. When any application on your
> computer wants to send an internet packet, the operating system drops
> it into that mailbox. But instead of a postman picking it up, my
> program is sitting inside the mailbox. It encrypts the packet, ships
> it across the real network over TCP port 51820, and the program on
> the other end drops the decrypted packet into its own mailbox, where
> the destination's operating system picks it up as if it had just
> arrived normally."

Then explain the green box in the middle:

> "Before any real traffic flows, the two sides perform a four-message
> handshake — the green box. That handshake is what we cover next."

Transition: "The handshake is the heart of the whole system."

---

## Slide 5 — Custom Handshake Protocol

> "When the client first connects, neither side knows the other. Before
> they can send any encrypted data they need to agree on a secret key —
> and they need to do this over a network where, in principle, anyone
> could be listening. The protocol I designed solves this in four short
> messages."

Walk the four boxes left to right:

> "Message one: the client says hello and includes a freshly-generated
> public key. Message two: the server replies with its own freshly-
> generated public key, plus a 16-byte random number called a challenge.
> At this exact point both sides — independently, locally, without ever
> sending it — compute the *same* shared secret using a piece of math
> called Diffie-Hellman."

Use the famous paint analogy:

> "If that sounds like magic: imagine you and I each pick a secret colour
> of paint. We each mix our secret with a public colour and send the
> mixture to each other. When I add my secret to your mixture, and you
> add your secret to my mixture, we both end up with the same final
> shade — but anyone watching the exchange only ever saw the two
> mixtures, never our original secrets. Diffie-Hellman is the math
> version of that."

Continue:

> "Message three: the client proves it really did compute the same
> secret by sending a fingerprint over the random challenge. The server
> verifies it. Message four: the server assigns the client a unique
> session ID and a virtual IP address — for example 10.8.0.2 — and from
> the very next byte the tunnel is open."

Transition: "Now let's look at the actual cryptography behind that
handshake."

---

## Slide 6 — Cryptographic Stack

> "There are three layers, and each is a well-known, peer-reviewed
> algorithm. I implemented none of these from scratch — that would be
> dangerous — but I *composed* them myself."

Take each box in turn:

> "Curve25519 is the math we just talked about — the paint-mixing
> trick. It uses 32-byte keys, which is small compared to older
> alternatives like RSA, and it's resistant to timing attacks."

> "HKDF is a key derivation function. The raw output of Diffie-Hellman
> isn't quite random enough to use directly as an encryption key — it
> has subtle statistical biases. HKDF is the equivalent of kneading
> dough: you put in a lumpy ingredient, you turn out two perfectly
> smooth, perfectly independent keys, one for encryption and one for
> authentication."

> "ChaCha20-Poly1305 is the actual encryption. Every packet that flows
> through the tunnel is sealed with this algorithm. ChaCha20 scrambles
> the contents — that's the encryption part — and Poly1305 adds a
> small tag at the end so the receiver can detect even a one-bit change
> by an attacker. If the tag doesn't match, the receiver drops the
> packet."

Transition: "That's the theory. Now how is it actually written in Go?"

---

## Slide 7 — Go Implementation Highlights

> "Four implementation choices are worth calling out."

Walk the quadrants:

> "First, the TUN interface. Most VPN tutorials use a wrapper library
> for the virtual network card. I didn't. I talk directly to the Linux
> kernel using a system call called `ioctl`. The whole thing fits in
> about forty lines of code, no external dependencies, no C bindings."

> "Second, concurrency. Go has a feature called goroutines — they are
> like extremely lightweight threads, so cheap that you can have
> thousands of them. For every connected client, my server spawns one
> reader and one writer goroutine. They communicate through channels,
> which are like type-safe queues. The result is that the server handles
> many simultaneous tunnels without any of the complexity of traditional
> threading."

> "Third, the command-line interface. The same binary runs as either
> `govpn server` or `govpn client` depending on the subcommand — the
> same pattern you see in `git clone` versus `git commit`. This is
> done with a library called cobra."

> "Fourth, logging. Every event the program emits — handshake completed,
> session opened, bytes transferred, frame rejected — is written as a
> single line of JSON. That makes the logs machine-readable: you can
> pipe them straight into a monitoring tool or just search them with
> standard Unix tools."

Transition: "Let me show you what one encrypted packet actually looks
like on the wire."

---

## Slide 8 — Wire Protocol & Frame Format

> "Every encrypted packet — what I call a frame — has exactly four
> parts laid out in sequence. From left to right: a two-byte length so
> the receiver knows where the frame ends; a twelve-byte nonce, which
> is a fresh random number unique to every single frame; the actual
> ciphertext, which is the encrypted IP packet; and a sixteen-byte
> authentication tag that proves the frame hasn't been tampered with."

Briefly explain why a per-frame nonce is critical:

> "The fresh nonce per frame is not a stylistic choice — it's a
> security requirement. If you ever encrypt two different packets with
> the same key *and* the same nonce, the whole encryption falls apart.
> So every frame gets its own random nonce, sent in the clear because
> it has to be — the receiver needs it to decrypt."

Then sweep the right column:

> "And these are the four design decisions worth justifying: I chose
> TCP for the outer transport because it simplifies framing — the
> trade-off is documented honestly in the report. I chose Curve25519
> over RSA because it's faster and smaller. I used HKDF rather than
> raw Diffie-Hellman output because, as I mentioned, raw ECDH is not
> uniformly random. And I picked ChaCha20 over AES-GCM because
> ChaCha20 is constant-time even on hardware without specialized AES
> acceleration, which makes it simpler to implement securely in pure
> Go."

Transition: "So — what works, and what did I learn?"

---

## Slide 9 — Results & Learnings

> "On the left, what was actually built. There is a working Linux
> client and server. I have run real applications through the tunnel —
> ping, web browsing, SSH. The custom four-message handshake works.
> ChaCha20-Poly1305 runs on every frame. The TUN interface goes
> straight to the kernel without any C wrapper. The server handles
> multiple clients at once. The whole thing ships as one statically-
> linked binary, about four megabytes."

Then the lessons:

> "On the right, the most important things I learned. The kernel
> framing for the TUN device is surprisingly fussy — get one flag
> wrong and you find an extra byte at the front of every packet that
> nobody documents clearly. Nonce management is non-negotiable; one
> mistake there and the entire encryption layer is worthless. Key
> separation — having different keys for encryption versus
> authentication — is something you only really internalize once you
> implement HKDF yourself. And in Go specifically, naive goroutine code
> leaks workers; you need explicit context cancellation and channel
> draining to clean up properly."

Pause and land the big lesson:

> "The single most important takeaway from this project is this: the
> primitives — Curve25519, HKDF, ChaCha20-Poly1305 — are not where the
> bugs live. The bugs live in *how you compose them*. That's a kind of
> understanding you simply cannot get from using a black-box library."

Transition: "That's the project. I'm happy to take questions."

---

## Slide 10 — Thank You

> "Thank you. The five tags at the bottom — custom protocol,
> ECDH + HKDF, ChaCha20-Poly1305, Go goroutines, TUN interface — are
> the five things I'd be most happy to dig into in the question round.
> I've also got the full source on my laptop if you'd like me to walk
> through any specific file."

---

## Generic Q&A fallback lines

If you don't know an answer, these are safe pivots:

- "That's a great question — the closest thing in the code is
  `internal/<package>/<file>.go`; let me pull it up."
- "I made a simplifying assumption there, and I cover it explicitly in
  the Caveats chapter of the report."
- "That's exactly the future-work item I called out — it's in the
  report under section 11."

---

## Pace reminder

Roughly one minute per content slide (slides 3–9), thirty seconds on
title/agenda/thank-you. Total ≈ 8–10 minutes, leaving plenty of time
for the question round.
