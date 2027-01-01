package sockets.java.simple_tcp;


import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;

public class Client extends Thread {

    private final int port;

    private final String address;

    private Socket socket;

    private final String clientName;

    public Client(String address, int port, String clientName) {
        this.clientName = clientName;
        this.address = address;
        this.port = port;
        this.socket = new Socket();
    }

    public void run() {
        try {
            socket.connect(new InetSocketAddress(address, port));
        } catch (IOException e) {
            throw new RuntimeException(e);
        }
    }

    public void close() throws IOException {
        socket.close();
    }

    public void sendMessage(String message) throws IOException {
        socket.getOutputStream().write((clientName + " : " + message + "\n").getBytes());
        socket.getOutputStream().flush();
    }

    public int getPort() { return port; }
    public String getAddress() { return address; }
    public Socket getSocket() { return socket; }
    public void setSocket(Socket value) { this.socket = value; }
    public String getClientName() { return clientName; }
}
