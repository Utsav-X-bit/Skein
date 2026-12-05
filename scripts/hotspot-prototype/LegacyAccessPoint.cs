// Experimental native access point. No ICS, NAT or driver installation.
using System;
using System.Collections.Generic;
using Windows.Foundation;
using Windows.Devices.WiFiDirect;
using Windows.Security.Credentials;

namespace Skein.HotspotPrototype
{
    public sealed class LegacyAccessPoint : IDisposable
    {
        private readonly object gate = new object();
        private readonly List<WiFiDirectDevice> devices = new List<WiFiDirectDevice>();
        private WiFiDirectAdvertisementPublisher publisher;
        private WiFiDirectConnectionListener listener;
        private bool disposed;
        private TypedEventHandler<WiFiDirectAdvertisementPublisher, WiFiDirectAdvertisementPublisherStatusChangedEventArgs> statusHandler;
        private TypedEventHandler<WiFiDirectConnectionListener, WiFiDirectConnectionRequestedEventArgs> connectionHandler;
        public string LastError { get; private set; }
        public string Status { get { return publisher == null ? "Stopped" : publisher.Status.ToString(); } }
        public int ClientCount { get { lock (gate) { return devices.Count; } } }
        public string[] Endpoints {
            get {
                lock (gate) {
                    var result = new List<string>();
                    foreach (var device in devices) {
                        foreach (var pair in device.GetConnectionEndpointPairs()) {
                            result.Add(pair.LocalHostName.DisplayName + " -> " + pair.RemoteHostName.DisplayName);
                        }
                    }
                    return result.ToArray();
                }
            }
        }
        public void Start(string ssid, string password)
        {
            publisher = new WiFiDirectAdvertisementPublisher();
            statusHandler = (sender, args) => {
                if (args.Error != WiFiDirectError.Success) LastError = args.Error.ToString();
            };
            publisher.StatusChanged += statusHandler;
            listener = new WiFiDirectConnectionListener();
            connectionHandler = (sender, args) => {
                WiFiDirectConnectionRequest request = null;
                try {
                    request = args.GetConnectionRequest();
                    var pending = WiFiDirectDevice.FromIdAsync(request.DeviceInformation.Id);
                    pending.Completed = (operation, status) => {
                        try {
                            var device = operation.GetResults();
                            if (device == null) { LastError = "Windows did not open the client connection."; return; }
                            lock (gate) { if (disposed) device.Dispose(); else devices.Add(device); }
                        } catch (Exception exception) { LastError = exception.Message; }
                        finally { request.Dispose(); }
                    };
                } catch (Exception exception) {
                    if (request != null) request.Dispose();
                    LastError = exception.Message;
                }
            };
            listener.ConnectionRequested += connectionHandler;
            publisher.Advertisement.IsAutonomousGroupOwnerEnabled = true;
            publisher.Advertisement.LegacySettings.IsEnabled = true;
            publisher.Advertisement.LegacySettings.Ssid = ssid;
            var credential = new PasswordCredential();
            credential.Password = password;
            publisher.Advertisement.LegacySettings.Passphrase = credential;
            publisher.Start();
        }
        public void Dispose()
        {
            lock (gate) { disposed = true; }
            if (publisher != null) publisher.StatusChanged -= statusHandler;
            if (listener != null) listener.ConnectionRequested -= connectionHandler;
            WiFiDirectDevice[] closing;
            lock (gate) {
                closing = devices.ToArray();
                devices.Clear();
            }
            // Native disposal can wait for callbacks. Never hold the callback
            // lock while waiting for Windows to release a client connection.
            foreach (var device in closing) device.Dispose();
            if (publisher != null) publisher.Stop();
            listener = null;
            publisher = null;
        }
    }
}
