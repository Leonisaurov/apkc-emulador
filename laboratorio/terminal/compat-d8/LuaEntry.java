/** Enables the author's unchanged LuaJ console CLI in the laboratory's -jar entry contract. */
public final class LuaEntry {
    public static void main(String[] args) throws Exception {
        lua.main(new String[]{"-i"});
    }
}
