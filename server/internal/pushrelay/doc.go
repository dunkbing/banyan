// Package pushrelay is the APNs push relay that banyan hosts at https://push.banyan.invalid (`banyan push-relay`).
//
// The App Store build of the Banyan app accepts only pushes signed with the banyan APNs key, which self-hosted
// servers do not have. Phones register their APNs token here and get back a sealed device blob (AES-256-GCM, opaque
// to the Banyan server) and a device_key. Banyan servers send the blob with a notice; the relay opens it and sends the
// push to APNs.
//
// The relay stores nothing and opens no database. It never logs device tokens, blobs, titles or bodies. It imports
// no other Banyan package: the Banyan server talks to it as JSON over HTTP.
package pushrelay
