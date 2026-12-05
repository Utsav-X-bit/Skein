using System;
using System.Collections.Generic;
using Windows.Devices.WiFiDirect;
using Windows.Foundation;
using Windows.Security.Credentials;

namespace Skein.NativeHotspot
{
    public sealed class ClientInfo
    {
        public string ID;
        public string Name;
        public string Address;
        public string AdapterID;
        public string LocalAddress;
    }

    // Wi-Fi Direct lifetime belongs to this signed-in user's desktop process.
    // No Windows Internet Connection Sharing or address settings are changed.
    public sealed class AccessPoint : IDisposable
    {
        private sealed class Client
        {
            public WiFiDirectDevice Device;
            public string Name;
            public string ID;
            public string Key;
        }
        private readonly object gate = new object();
        private readonly Dictionary<string, Client> clients = new Dictionary<string, Client>();
        private readonly HashSet<object> pending = new HashSet<object>();
        private WiFiDirectAdvertisementPublisher publisher;
        private WiFiDirectConnectionListener listener;
        private TypedEventHandler<WiFiDirectAdvertisementPublisher, WiFiDirectAdvertisementPublisherStatusChangedEventArgs> onStatus;
        private TypedEventHandler<WiFiDirectConnectionListener, WiFiDirectConnectionRequestedEventArgs> onConnection;
        private bool disposed;
        private int serial;
        public string LastError { get; private set; }
        public string Status { get { return publisher == null ? "Stopped" : publisher.Status.ToString(); } }

        public void Start(string ssid, string password)
        {
            if (publisher != null || disposed) throw new InvalidOperationException("Create a new access point before starting it.");
            publisher = new WiFiDirectAdvertisementPublisher();
            onStatus = (sender, args) => {
                if (args.Error != WiFiDirectError.Success) LastError = args.Error.ToString();
            };
            publisher.StatusChanged += onStatus;
            listener = new WiFiDirectConnectionListener();
            onConnection = (sender, args) => {
                WiFiDirectConnectionRequest request = null;
                try {
                    request = args.GetConnectionRequest();
                    string name = request.DeviceInformation.Name;
                    var operation = WiFiDirectDevice.FromIdAsync(request.DeviceInformation.Id);
                    lock (gate) { pending.Add(operation); }
                    operation.Completed = (completed, status) => {
                        WiFiDirectDevice old = null;
                        try {
                            var device = completed.GetResults();
                            if (device == null) { LastError = "Windows could not open a hotspot client connection."; return; }
                            lock (gate) {
                                if (disposed) old = device;
                                else {
                                    Client previous;
                                    if (clients.TryGetValue(device.DeviceId, out previous)) old = previous.Device;
                                    clients[device.DeviceId] = new Client { Device = device, Name = name, ID = "native-" + (++serial), Key = device.DeviceId };
                                }
                            }
                        } catch (Exception) { LastError = "A hotspot client connection could not be established."; }
                        finally {
                            lock (gate) { pending.Remove(completed); }
                            try { request.Dispose(); } catch (Exception) {}
                            if (old != null) { try { old.Dispose(); } catch (Exception) {} }
                        }
                    };
                } catch (Exception) {
                    if (request != null) request.Dispose();
                    LastError = "Windows could not accept a hotspot client connection.";
                }
            };
            listener.ConnectionRequested += onConnection;
            publisher.Advertisement.IsAutonomousGroupOwnerEnabled = true;
            publisher.Advertisement.LegacySettings.IsEnabled = true;
            publisher.Advertisement.LegacySettings.Ssid = ssid;
            var credential = new PasswordCredential();
            credential.Password = password;
            publisher.Advertisement.LegacySettings.Passphrase = credential;
            publisher.Start();
        }

        public ClientInfo[] Snapshot()
        {
            Client[] snapshot;
            lock (gate) { snapshot = new List<Client>(clients.Values).ToArray(); }
            var result = new List<ClientInfo>();
            foreach (var client in snapshot) {
                try {
                    if (client.Device.ConnectionStatus != WiFiDirectConnectionStatus.Connected) { Remove(client); continue; }
                    foreach (var pair in client.Device.GetConnectionEndpointPairs()) {
                        // The adapter identity comes from the actual connection,
                        // not from a vendor-specific adapter name or description.
                        var info = pair.LocalHostName.IPInformation;
                        var address = pair.RemoteHostName.DisplayName;
                        if (address.IndexOf(':') >= 0) continue; // IPv4 milestone
                        result.Add(new ClientInfo { ID = client.ID, Name = client.Name,
                            Address = address, LocalAddress = pair.LocalHostName.DisplayName,
                            AdapterID = info == null || info.NetworkAdapter == null ? "" : info.NetworkAdapter.NetworkAdapterId.ToString() });
                        break;
                    }
                } catch (Exception) { Remove(client); }
            }
            return result.ToArray();
        }
        private void Remove(Client client)
        {
            bool removed = false;
            lock (gate) {
                Client current;
                if (clients.TryGetValue(client.Key, out current) && Object.ReferenceEquals(current, client)) {
                    clients.Remove(client.Key); removed = true;
                }
            }
            if (removed) { try { client.Device.Dispose(); } catch (Exception) {} }
        }
        public void Dispose()
        {
            lock (gate) { if (disposed) return; disposed = true; }
            if (publisher != null) publisher.StatusChanged -= onStatus;
            if (listener != null) listener.ConnectionRequested -= onConnection;
            Client[] closing;
            lock (gate) { closing = new List<Client>(clients.Values).ToArray(); clients.Clear(); }
            // Never hold the callback lock across native device disposal.
            foreach (var client in closing) { try { client.Device.Dispose(); } catch (Exception) {} }
            if (publisher != null) publisher.Stop();
            listener = null; publisher = null;
        }
    }
}
